module llm-proxy-stacks/agents

go 1.26.12

require llm-proxy-stacks/sdk v0.0.0

require (
	github.com/google/jsonschema-go v0.4.2 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.2 // indirect
	golang.org/x/text v0.41.0 // indirect
	golang.org/x/time v0.14.0 // indirect
)

require (
	github.com/mark3labs/mcp-go v1.10.0
	github.com/spf13/cast v1.7.1 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	gopkg.in/yaml.v3 v3.0.1
)

replace llm-proxy-stacks/sdk => ../sdk
