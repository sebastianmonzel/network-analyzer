package staticassets

import "embed"

//go:embed *.html *.js *.css *.yaml views/*
var Files embed.FS
