package main

import (
	"os"

	"github.com/grafana/grafana-plugin-sdk-go/backend/datasource"
	"github.com/daniel100097/grafana-signoz-datasource/pkg/plugin"
)

func main() {
	if err := datasource.Manage("daniel100097-signoz-datasource", plugin.NewDatasource, datasource.ManageOpts{}); err != nil {
		os.Exit(1)
	}
}
