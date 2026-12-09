package service

import (
	"context"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/sirupsen/logrus"

	"github.com/free5gc/openapi"
	NFManagement "github.com/free5gc/openapi/nrf/NFMgmt"
	"github.com/free5gc/openapi/oauth"
	udr_context "github.com/free5gc/udr/internal/context"
	"github.com/free5gc/udr/internal/logger"
	"github.com/free5gc/udr/internal/sbi"
	"github.com/free5gc/udr/internal/sbi/consumer"
	"github.com/free5gc/udr/internal/sbi/processor"
	"github.com/free5gc/udr/pkg/app"
	"github.com/free5gc/udr/pkg/factory"
	"github.com/free5gc/util/metrics"
	"github.com/free5gc/util/metrics/utils"
	"github.com/free5gc/util/mongoapi"
)

type UdrApp struct {
	cfg    *factory.Config
	udrCtx *udr_context.UDRContext

	ctx    context.Context
	cancel context.CancelFunc

	wg            sync.WaitGroup
	sbiServer     *sbi.Server
	metricsServer *metrics.Server
	processor     *processor.Processor
	consumer      *consumer.Consumer
}

var _ app.App = &UdrApp{}

func NewApp(ctx context.Context, cfg *factory.Config, tlsKeyLogPath string) (*UdrApp, error) {
	if cfg.GetTLSCAPath() != "" && cfg.Configuration.Sbi.Scheme != "https" {
		return nil, fmt.Errorf("SBI mutual TLS requires sbi.scheme=https")
	}
	tlsOptions := openapi.HTTP2ClientTLSOptions{}
	if cfg.GetTLSCAPath() != "" {
		tlsOptions = openapi.HTTP2ClientTLSOptions{
			CAFile: cfg.GetTLSCAPath(), CertFile: cfg.GetCertPemPath(), KeyFile: cfg.GetCertKeyPath(),
			NRFURI: cfg.Configuration.NrfUri,
		}
		certificateID, err := oauth.NFInstanceIDFromCertificate(cfg.GetCertPemPath())
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(certificateID, cfg.GetNfInstanceId()) {
			return nil, fmt.Errorf("SBI TLS certificate NF instance ID does not match the configured NF instance ID")
		}
	}
	if err := openapi.ConfigureHTTP2ClientsWithTLS(
		cfg.GetReadIdleTimeout(), cfg.GetPingTimeout(), tlsOptions, cfg.GetTLSVerify(),
	); err != nil {
		return nil, err
	}
	udr_context.Init()

	udr := &UdrApp{
		cfg:    cfg,
		udrCtx: udr_context.GetSelf(),
		wg:     sync.WaitGroup{},
	}
	udr.ctx, udr.cancel = context.WithCancel(ctx)

	udr.SetLogEnable(cfg.GetLogEnable())
	udr.SetLogLevel(cfg.GetLogLevel())
	udr.SetReportCaller(cfg.GetLogReportCaller())

	processor := processor.NewProcessor(udr)
	udr.processor = processor

	consumer, err := consumer.NewConsumer(udr)
	if err != nil {
		return nil, err
	}
	udr.consumer = consumer

	udr.sbiServer = sbi.NewServer(udr, tlsKeyLogPath)

	features := map[utils.MetricTypeEnabled]bool{utils.SBI: true}
	customMetrics := make(map[utils.MetricTypeEnabled][]prometheus.Collector)
	if cfg.AreMetricsEnabled() {
		var err error
		if udr.metricsServer, err = metrics.NewServer(
			getInitMetrics(cfg, features, customMetrics), tlsKeyLogPath, logger.InitLog, cfg.GetIdleTimeout(),
		); err != nil {
			return nil, err
		}
	}

	return udr, nil
}

func getInitMetrics(
	cfg *factory.Config,
	features map[utils.MetricTypeEnabled]bool,
	customMetrics map[utils.MetricTypeEnabled][]prometheus.Collector,
) metrics.InitMetrics {
	metricsInfo := metrics.Metrics{
		BindingIPv4: cfg.GetMetricsBindingAddr(),
		Scheme:      cfg.GetMetricsScheme(),
		Namespace:   cfg.GetMetricsNamespace(),
		Port:        cfg.GetMetricsPort(),
		Tls: metrics.Tls{
			Key: cfg.GetMetricsCertKeyPath(),
			Pem: cfg.GetMetricsCertPemPath(),
		},
	}

	return metrics.NewInitMetrics(metricsInfo, "udr", features, customMetrics)
}

func (a *UdrApp) Consumer() *consumer.Consumer {
	return a.consumer
}

func (a *UdrApp) Processor() *processor.Processor {
	return a.processor
}

func (a *UdrApp) Config() *factory.Config {
	return a.cfg
}

func (a *UdrApp) Context() *udr_context.UDRContext {
	return a.udrCtx
}

func (a *UdrApp) SetLogEnable(enable bool) {
	logger.MainLog.Infof("Log enable is set to [%v]", enable)
	if enable && logger.Log.Out == os.Stderr {
		return
	} else if !enable && logger.Log.Out == io.Discard {
		return
	}
	a.cfg.SetLogEnable(enable)
	if enable {
		logger.Log.SetOutput(os.Stderr)
	} else {
		logger.Log.SetOutput(io.Discard)
	}
}

func (a *UdrApp) SetLogLevel(level string) {
	lvl, err := logrus.ParseLevel(level)
	if err != nil {
		logger.MainLog.Warnf("Log level [%s] is invalid", level)
		return
	}
	logger.MainLog.Infof("Log level is set to [%s]", level)
	if lvl == logger.Log.GetLevel() {
		return
	}
	a.cfg.SetLogLevel(level)
	logger.Log.SetLevel(lvl)
}

func (a *UdrApp) SetReportCaller(reportCaller bool) {
	logger.MainLog.Infof("Report Caller is set to [%v]", reportCaller)
	if reportCaller == logger.Log.ReportCaller {
		return
	}
	a.cfg.SetLogReportCaller(reportCaller)
	logger.Log.SetReportCaller(reportCaller)
}

func (u *UdrApp) registerToNrf(ctx context.Context) error {
	if err := u.consumer.SendRegisterNFInstance(ctx, true); err != nil {
		return fmt.Errorf("send register NFInstance error[%s]", err.Error())
	}

	return nil
}

func (a *UdrApp) deregisterFromNrf() {
	err := a.consumer.SendDeregisterNFInstance()
	if err != nil {
		switch apiErr := err.(type) {
		case openapi.GenericOpenAPIError:
			switch errModel := apiErr.Model().(type) {
			case NFManagement.DeregisterNFInstanceError:
				pd := &errModel.ProblemDetails
				logger.InitLog.Errorf("Deregister NF instance Failed Problem[%+v]", pd)
			case error:
				logger.InitLog.Errorf("Deregister NF instance Error[%+v]", err)
			}
		case error:
			logger.InitLog.Errorf("Deregister NF instance Error[%+v]", err)
		}
		logger.InitLog.Errorf("Deregister NF instance Error[%+v]", err)
	}

	logger.InitLog.Infof("Deregister from NRF successfully")
}

func (a *UdrApp) Start() {
	err := a.registerToNrf(a.ctx)
	registered := err == nil
	if err != nil {
		logger.InitLog.Errorf("register to NRF failed: %v", err)
		return
	} else {
		logger.InitLog.Infof("register to NRF successfully")
	}

	// get config file info
	logger.InitLog.Infoln("Server started")
	config := factory.UdrConfig
	mongodb := config.Configuration.Mongodb

	logger.InitLog.Infof("UDR Config Info: Version[%s] Description[%s]", config.Info.Version, config.Info.Description)

	// Connect to MongoDB
	if err := mongoapi.SetMongoDB(mongodb.Name, mongodb.Url); err != nil {
		logger.InitLog.Errorf("UDR start set MongoDB error: %+v", err)
		return
	}

	// Graceful deregister when panic
	defer func() {
		if p := recover(); p != nil {
			logger.InitLog.Errorf("panic: %v\n%s", p, string(debug.Stack()))
			a.deregisterFromNrf()
		}
	}()

	if registered {
		// Only a registered profile has something to keep alive.
		a.Consumer().StartHeartbeat(a.ctx, &a.wg)
	}

	a.sbiServer.Run(&a.wg)
	if a.cfg.AreMetricsEnabled() && a.metricsServer != nil {
		go func() {
			a.metricsServer.Run(&a.wg)
		}()
	}

	a.wg.Add(1)
	go a.listenShutdown(a.ctx)

	a.WaitRoutineStopped()
}

func (a *UdrApp) listenShutdown(ctx context.Context) {
	defer a.wg.Done()

	<-ctx.Done()
	a.terminateProcedure()
}

func (a *UdrApp) Terminate() {
	a.cancel()
}

func (a *UdrApp) terminateProcedure() {
	logger.MainLog.Infof("Terminating UDR...")
	a.CallServerStop()

	// no heartbeat PATCH or re-registration PUT may land after the deregistration
	a.Consumer().WaitHeartbeatStopped()

	a.deregisterFromNrf()
}

func (a *UdrApp) CallServerStop() {
	if a.sbiServer != nil {
		a.sbiServer.Shutdown()
	}

	if a.metricsServer != nil {
		a.metricsServer.Stop()
		logger.MainLog.Infof("UDR Metrics Server terminated")
	}
}

func (a *UdrApp) WaitRoutineStopped() {
	a.wg.Wait()
	logger.MainLog.Infof("UDR terminated")
}
