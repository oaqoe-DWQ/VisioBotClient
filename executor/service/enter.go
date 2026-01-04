package service

import (
	"github.com/lingcetech/visiobotclient/executor/service/device"
	"github.com/lingcetech/visiobotclient/executor/service/model"
	"github.com/lingcetech/visiobotclient/executor/service/qiniu"
	"github.com/lingcetech/visiobotclient/executor/service/system"
	"github.com/lingcetech/visiobotclient/executor/service/task"
	"github.com/lingcetech/visiobotclient/executor/service/testcase"
	"github.com/lingcetech/visiobotclient/executor/service/testreport"
	"github.com/lingcetech/visiobotclient/executor/service/testsuite"
	"github.com/lingcetech/visiobotclient/executor/service/uiagent"
	"github.com/lingcetech/visiobotclient/executor/service/uicase"
)

var ServiceGroupApp = new(ServiceGroup)

type ServiceGroup struct {
	Device     device.DeviceService
	Task       task.TaskService
	Model      model.ModelService
	UICase     uicase.CaseService
	TestCase   testcase.TestCaseService
	TestReport testreport.TestReportService
	TestSuite  testsuite.SuiteService
	UIAgent    uiagent.UIAgentService
	Qiniu      qiniu.QiniuService
	System     system.SystemService
}
