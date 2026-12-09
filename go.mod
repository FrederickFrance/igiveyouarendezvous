module github.com/FrederickFrance/igiveyouarendezvous

go 1.27.4

require (
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3
	github.com/stretchr/testify v1.12.1
	go.yaml.in/yaml/v4 v4.0.0
)

require (
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/text v0.43.0 // indirect
)

// Tagged by mistake on the code of v0.27.0.
retract v0.28.0
