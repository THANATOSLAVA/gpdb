package shared

type GreenplumConnection struct {
	Database string `yaml:"DATABASE"`
	User     string `yaml:"USER"`
	Password string `yaml:"PASSWORD"`
	Host     string `yaml:"HOST"`
	Port     int    `yaml:"PORT"`
}
