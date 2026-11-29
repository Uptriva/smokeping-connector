package output

import "github.com/uptriva/smokeping-connector/internal/config"

func testPromCfg() config.PrometheusOutput {
	return config.PrometheusOutput{Enabled: true, Listen: ":0"}
}
