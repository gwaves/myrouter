package dashboard

import (
	"embed"
)

//go:embed web/dashboard/*
//go:embed web/dashboard/static/css/*
//go:embed web/dashboard/static/js/*
var webFS embed.FS
