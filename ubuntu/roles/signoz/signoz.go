// Package signoz writes the password of SigNoz's root user and ClickHouse's volume, waits for
// SigNoz's API, and sets its retention and dashboards through that API.
package signoz

// Dir is the compose project's directory, which holds the compose files and root.env.
const Dir = "/opt/signoz"
