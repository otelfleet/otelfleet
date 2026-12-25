package otelconfig

const DefaultOtelConfig = `receivers:
  nop:

processors:
  batch:

exporters:
  debug:

extensions:
  health_check:

service:
  extensions: [health_check]
  pipelines:
    traces:
      receivers: [nop]
      processors: [batch]
      exporters: [debug]
    metrics:
      receivers: [nop]
      processors: [batch]
      exporters: [debug]
    logs:
      receivers: [nop]
      processors: [batch]
      exporters: [debug]
`

var DefaultOtelPartialConfig = mustPartial(DefaultOtelConfig)

func mustPartial(config string) Partial {
	partial, err := ConfigBytesToPartial([]byte(config))
	if err != nil {
		panic(err)
	}
	return partial
}
