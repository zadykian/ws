package values

// Default returns each key's default value, with the values that follow the machine's size empty.
func Default() Values {
	return Values{
		Base: Base{Locale: "en_US.UTF-8", Swappiness: 10, NightlyUpgrades: true},
		Claude: Claude{
			// Each OTEL_LOG_ key adds content that claude leaves out by default, so that SigNoz holds a
			// session whole. ENABLE_BETA_TRACING_DETAILED stays off: claude calls it a debugging mode,
			// outside its spans' schema. OTEL_RESOURCE_INCLUDE_HOST has claude name its machine as it
			// starts: a fixed OTEL_RESOURCE_ATTRIBUTES would give a fork its parent's name.
			TelemetryEnv: map[string]string{
				"CLAUDE_CODE_ENABLE_TELEMETRY":        "1",
				"OTEL_METRICS_EXPORTER":               "otlp",
				"OTEL_EXPORTER_OTLP_PROTOCOL":         "grpc",
				"OTEL_EXPORTER_OTLP_ENDPOINT":         "http://127.0.0.1:4317",
				"OTEL_TRACES_EXPORTER":                "otlp",
				"OTEL_LOGS_EXPORTER":                  "otlp",
				"CLAUDE_CODE_ENHANCED_TELEMETRY_BETA": "1",
				"OTEL_LOG_TOOL_DETAILS":               "1",
				"OTEL_LOG_USER_PROMPTS":               "1",
				"OTEL_LOG_ASSISTANT_RESPONSES":        "1",
				"OTEL_LOG_TOOL_CONTENT":               "1",
				"OTEL_LOG_RAW_API_BODIES":             "1",
				"OTEL_LOG_MANAGED_SETTINGS":           "1",
				"OTEL_METRICS_INCLUDE_VERSION":        "true",
				"OTEL_METRICS_INCLUDE_ENTRYPOINT":     "true",
				"OTEL_METRICS_INCLUDE_REPOSITORY":     "true",
				"OTEL_RESOURCE_INCLUDE_HOST":          "1",
			},
		},
		Docker: Docker{
			LogMaxSize: "10m", LogMaxFile: 3, MemorySwapMax: "0",
			BridgeIP: "172.17.0.1", BridgePrefixLength: 16,
			AddressPool: "172.16.0.0/12", AddressPoolSize: 20,
			PublishIP: "127.0.0.1", BuildCacheKeepDays: 90,
		},
		Ikeward: IkewardGuest{},
		Zed:     Zed{Nofile: 65536},
	}
}
