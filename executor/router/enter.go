package router

import (
	"github.com/lingcetech/visiobotclient/executor/router/device"
	"github.com/lingcetech/visiobotclient/executor/router/model"
	"github.com/lingcetech/visiobotclient/executor/router/qiniu"
	"github.com/lingcetech/visiobotclient/executor/router/system"
	"github.com/lingcetech/visiobotclient/executor/router/task"
	"github.com/lingcetech/visiobotclient/executor/router/testcase"
	"github.com/lingcetech/visiobotclient/executor/router/testreport"
	"github.com/lingcetech/visiobotclient/executor/router/testsuite"
	"github.com/lingcetech/visiobotclient/executor/router/uiagent"
	"github.com/lingcetech/visiobotclient/executor/router/uicase"
)

var RouterGroupApp = new(RouterGroup)

type RouterGroup struct {
	Device     device.RouterGroup
	Task       task.RouterGroup
	Model      model.RouterGroup
	UICase     uicase.RouterGroup
	TestCase   testcase.RouterGroup
	TestReport testreport.RouterGroup
	TestSuite  testsuite.RouterGroup
	UIAgent    uiagent.RouterGroup
	Qiniu      qiniu.RouterGroup
	System     system.RouterGroup
}
