package automation

import _ "embed"

const runnerScriptFileName = "runner.cjs"

//go:embed assets/runner.cjs
var runnerScriptContent []byte

//go:embed assets/runner_shared.cjs
var runnerSharedScriptContent []byte

//go:embed assets/runner_browser.cjs
var runnerBrowserScriptContent []byte

//go:embed assets/runner_silent.cjs
var runnerSilentScriptContent []byte

//go:embed assets/runner_page_session.cjs
var runnerPageSessionScriptContent []byte

//go:embed assets/runner_page_refs.cjs
var runnerPageRefsScriptContent []byte

//go:embed assets/runner_page_settle.cjs
var runnerPageSettleScriptContent []byte

//go:embed assets/runner_page_observe.cjs
var runnerPageObserveScriptContent []byte

//go:embed assets/runner_page_api.cjs
var runnerPageAPIScriptContent []byte

//go:embed assets/runner_script_loader.cjs
var runnerScriptLoaderContent []byte

var runnerAssetFiles = map[string][]byte{
	runnerScriptFileName:       runnerScriptContent,
	"runner_shared.cjs":        runnerSharedScriptContent,
	"runner_browser.cjs":       runnerBrowserScriptContent,
	"runner_silent.cjs":        runnerSilentScriptContent,
	"runner_page_session.cjs":  runnerPageSessionScriptContent,
	"runner_page_refs.cjs":     runnerPageRefsScriptContent,
	"runner_page_settle.cjs":   runnerPageSettleScriptContent,
	"runner_page_observe.cjs":  runnerPageObserveScriptContent,
	"runner_page_api.cjs":      runnerPageAPIScriptContent,
	"runner_script_loader.cjs": runnerScriptLoaderContent,
}
