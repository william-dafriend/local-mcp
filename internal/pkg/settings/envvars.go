package settings

const (
	METRICS_PORT = "METRICS_PORT"
	MAXSIZE      = 1 << 20
)

func MetricsPort() int {
	return Required(METRICS_PORT, IntFromEnvVar)
}
