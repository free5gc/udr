package factory

import (
	"testing"

	"github.com/asaskevich/govalidator"

	"github.com/free5gc/util/nfheartbeat"
)

func TestGetNfHeartBeatTimer(t *testing.T) {
	tests := []struct {
		name string
		cfg  *Config
		want int32
	}{
		{
			name: "no configuration section",
			cfg:  &Config{},
			want: nfheartbeat.DefaultTimer,
		},
		{
			name: "option absent",
			cfg:  &Config{Configuration: &Configuration{}},
			want: nfheartbeat.DefaultTimer,
		},
		{
			name: "option set",
			cfg:  &Config{Configuration: &Configuration{NfHeartBeatTimer: 45}},
			want: 45,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.GetNfHeartBeatTimer(); got != tt.want {
				t.Errorf("GetNfHeartBeatTimer() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestNfHeartBeatTimerRange(t *testing.T) {
	// The range(1|3600) struct tag cannot reference constants; keep it aligned
	// with the bounds the NRF profile validator enforces.
	if nfheartbeat.MinTimer != 1 || nfheartbeat.MaxTimer != 3600 {
		t.Fatalf("range(1|3600) tag out of sync with nfheartbeat bounds [%d, %d]",
			nfheartbeat.MinTimer, nfheartbeat.MaxTimer)
	}

	tests := []struct {
		name    string
		timer   int32
		wantErr bool
	}{
		{name: "absent is optional", timer: 0},
		{name: "lower bound", timer: nfheartbeat.MinTimer},
		{name: "upper bound of 1 hour", timer: nfheartbeat.MaxTimer},
		{name: "above the upper bound", timer: nfheartbeat.MaxTimer + 1, wantErr: true},
		{name: "negative", timer: -1, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := govalidator.ValidateStruct(&Configuration{NfHeartBeatTimer: tt.timer})

			fieldErr := govalidator.ErrorByField(err, "NfHeartBeatTimer")
			if gotErr := fieldErr != ""; gotErr != tt.wantErr {
				t.Errorf("nfHeartBeatTimer %d: field error = %q, want error %v", tt.timer, fieldErr, tt.wantErr)
			}
		})
	}
}

func TestGetDbConfig(t *testing.T) {
	mongo := &Mongodb{Name: "free5gc", Url: "mongodb://127.0.0.1:27017"}
	postgres := &Postgresql{Dsn: "postgres://udr:password@127.0.0.1:5432/free5gc", Schema: "udr"}
	tests := []struct {
		name    string
		cfg     *Configuration
		want    *Mongodb
		wantPG  *Postgresql
		wantErr bool
	}{
		{name: "legacy", cfg: &Configuration{DbConnectorType: "mongodb", Mongodb: mongo}, want: mongo},
		{name: "new", cfg: &Configuration{Db: &DbConfig{Type: "mongodb", Mongodb: mongo}}, want: mongo},
		{name: "new takes precedence", cfg: &Configuration{
			Db: &DbConfig{Type: "mongodb", Mongodb: mongo}, DbConnectorType: "unsupported", Mongodb: &Mongodb{},
		}, want: mongo},
		{name: "invalid new does not fall back", cfg: &Configuration{
			Db: &DbConfig{Type: "postgresql"}, DbConnectorType: "mongodb", Mongodb: mongo,
		}, wantErr: true},
		{name: "postgresql", cfg: &Configuration{
			Db: &DbConfig{Type: "postgresql", Postgresql: postgres},
		}, wantPG: postgres},
		{name: "postgresql takes precedence", cfg: &Configuration{
			Db: &DbConfig{Type: "postgresql", Postgresql: postgres}, DbConnectorType: "mongodb", Mongodb: mongo,
		}, wantPG: postgres},
		{name: "empty PostgreSQL DSN", cfg: &Configuration{
			Db: &DbConfig{Type: "postgresql", Postgresql: &Postgresql{}},
		}, wantErr: true},
		{name: "missing configuration", wantErr: true},
		{name: "missing database", cfg: &Configuration{}, wantErr: true},
		{name: "missing mongodb block", cfg: &Configuration{Db: &DbConfig{Type: "mongodb"}}, wantErr: true},
		{name: "invalid URL", cfg: &Configuration{
			Db: &DbConfig{Type: "mongodb", Mongodb: &Mongodb{Name: "free5gc", Url: "invalid"}},
		}, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.cfg.GetDbConfig()
			if (err != nil) != tc.wantErr {
				t.Fatalf("GetDbConfig error = %v, want error %v", err, tc.wantErr)
			}
			if err == nil {
				if tc.wantPG != nil {
					if got.Type != "postgresql" || got.Postgresql != tc.wantPG {
						t.Fatalf("unexpected PostgreSQL config: %+v", got)
					}
				} else if got.Type != "mongodb" || got.Mongodb != tc.want {
					t.Fatalf("unexpected config: %+v", got)
				}
			}
		})
	}
}

func TestDatabaseConfigValidationErrorType(t *testing.T) {
	// ReadConfig expects validation errors to retain the existing aggregate type.
	cfg := &Configuration{Db: &DbConfig{Type: "mongodb"}}
	_, err := cfg.validate()
	if _, ok := err.(govalidator.Errors); !ok {
		t.Fatalf("expected govalidator.Errors, got %T: %v", err, err)
	}
}
