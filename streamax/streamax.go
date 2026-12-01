// ABOUTME: The dialect's message ids, its named values, and the five items it adds to a
// ABOUTME: 0x0200 location report.

package streamax

import (
	"encoding/binary"

	"github.com/assettrackhq/jt808"
)

// The messages a bus terminal sends. 0x0B0C is left out: no table and no implementation
// names it, so there is nothing here to guess at.
const (
	MsgSignon         jt808.MsgID = 0x0b01 // 运营登记, operating registration
	MsgStationEvent   jt808.MsgID = 0x0b02 // 到离站信息上报, arrival and departure
	MsgPointEvent     jt808.MsgID = 0x0b03 // 进出定点信息上报, entering and leaving a fixed point
	MsgViolation      jt808.MsgID = 0x0b04 // 违规信息上报
	MsgAttendance     jt808.MsgID = 0x0b05 // 考勤
	MsgTimeRequest    jt808.MsgID = 0x0b06 // 校时请求
	MsgPlanRequest    jt808.MsgID = 0x0b07 // 行车计划请求
	MsgRegistration   jt808.MsgID = 0x0b08 // 业务登记
	MsgServiceRequest jt808.MsgID = 0x0b09 // 业务请求
	MsgUpdateResult   jt808.MsgID = 0x0b0a // 升级结果上报
	MsgDeviceFault    jt808.MsgID = 0x0b0b // 设备故障上报
	MsgInfoReply      jt808.MsgID = 0x0b0d // 乘客信息查询应答
)

// The messages a dispatch platform sends. 0x8B04, 0x8B08 and 0x8B0B are left out for the
// same reason as 0x0B0C.
const (
	MsgDeparture       jt808.MsgID = 0x8b01 // 发车通知
	MsgServiceChange   jt808.MsgID = 0x8b02 // 业务变更指令
	MsgPlanChange      jt808.MsgID = 0x8b03 // 行车计划变更通知
	MsgAttendanceReply jt808.MsgID = 0x8b05 // 考勤应答
	MsgTimeReply       jt808.MsgID = 0x8b06 // 校时应答
	MsgPlan            jt808.MsgID = 0x8b07 // 行车计划下发
	MsgServiceReply    jt808.MsgID = 0x8b09 // 业务请求应答
	MsgUpdateNotice    jt808.MsgID = 0x8b0a // 升级通知
	MsgInfoPost        jt808.MsgID = 0x8b0c // 乘客信息发布
	MsgInfoQuery       jt808.MsgID = 0x8b0d // 乘客信息查询
)

// Name is the dialect's name for a message id, for logs that would otherwise print a bare
// number. It returns "" for an id the dialect does not define, which the root package's own
// MsgID.String then names.
func Name(id jt808.MsgID) string {
	switch id {
	case MsgSignon:
		return "signon"
	case MsgStationEvent:
		return "station event"
	case MsgPointEvent:
		return "fixed point event"
	case MsgViolation:
		return "violation"
	case MsgAttendance:
		return "attendance"
	case MsgTimeRequest:
		return "time request"
	case MsgPlanRequest:
		return "plan request"
	case MsgRegistration:
		return "service registration"
	case MsgServiceRequest:
		return "service request"
	case MsgUpdateResult:
		return "update result"
	case MsgDeviceFault:
		return "device fault"
	case MsgInfoReply:
		return "passenger info reply"
	case MsgDeparture:
		return "departure notice"
	case MsgServiceChange:
		return "service change"
	case MsgPlanChange:
		return "plan change"
	case MsgAttendanceReply:
		return "attendance reply"
	case MsgTimeReply:
		return "time reply"
	case MsgPlan:
		return "driving plan"
	case MsgServiceReply:
		return "service reply"
	case MsgUpdateNotice:
		return "update notice"
	case MsgInfoPost:
		return "passenger info"
	case MsgInfoQuery:
		return "passenger info query"
	}
	return ""
}

// The location additions the dialect defines. Four of the five ids are ones JT/T 1078 also
// spends, which is why they are read through the accessors below and only for terminals
// known to run bus-dispatch firmware; see the package comment.
const (
	AddVideoAlarm uint8 = 0x14 // 视频相关报警, a word of video alarm flags
	AddException  uint8 = 0x15 // 异常驾驶行为报警, the driving exception and how tired the driver is
	AddRoute      uint8 = 0x16 // 线路编码, the route the bus is working
	AddService    uint8 = 0x17 // 业务类型, what the bus is doing; one of the Traffic values
	AddSpeedLimit uint8 = 0xe4 // 限速值, the limit in force where the bus is, in 0.1 km/h
)

// Route is the route code a bus reports with its position, item 0x16.
func Route(l *jt808.Location) (uint32, bool) {
	b, ok := l.Addition(AddRoute)
	if !ok || len(b) != 4 {
		return 0, false
	}
	return binary.BigEndian.Uint32(b), true
}

// Service is what the bus is doing, item 0x17: one of the Traffic values. One byte here,
// against the two JT/T 1078 spends on the same id, so a wrongly-matched item is caught.
func Service(l *jt808.Location) (uint8, bool) {
	b, ok := l.Addition(AddService)
	if !ok || len(b) != 1 {
		return 0, false
	}
	return b[0], true
}

// VideoAlarm is the dialect's word of video alarm flags, item 0x14. It is four bytes wide,
// exactly as 1078's video fault word on the same id, so nothing but knowing the device
// tells the two apart.
func VideoAlarm(l *jt808.Location) (uint32, bool) {
	b, ok := l.Addition(AddVideoAlarm)
	if !ok || len(b) != 4 {
		return 0, false
	}
	return binary.BigEndian.Uint32(b), true
}

// Exception is the driving behaviour that tripped the alarm and the fatigue level behind
// it, item 0x15. Two bytes, against 1078's four on the same id.
func Exception(l *jt808.Location) (kind, fatigue uint8, ok bool) {
	b, found := l.Addition(AddException)
	if !found || len(b) != 2 {
		return 0, 0, false
	}
	return b[0], b[1], true
}

// SpeedLimit is the limit in force where the bus is, item 0xE4, in 0.1 km/h.
func SpeedLimit(l *jt808.Location) (uint16, bool) {
	b, ok := l.Addition(AddSpeedLimit)
	if !ok || len(b) != 2 {
		return 0, false
	}
	return binary.BigEndian.Uint16(b), true
}

// What a bus is doing, the 业务类型 of item 0x17 and of the dispatch messages. The first five
// are service; the rest is everything else a bus does on a working day.
const (
	TrafficOutbound uint8 = 0x01 // 上行
	TrafficInbound  uint8 = 0x02 // 下行
	TrafficLoop     uint8 = 0x03 // 环行
	TrafficHoldMain uint8 = 0x04 // 停主站, holding at the main terminus
	TrafficHoldSub  uint8 = 0x05 // 停副站, holding at the secondary terminus
	TrafficLeaving  uint8 = 0x80 // 出场, leaving the depot
	TrafficEntering uint8 = 0x81 // 进场, returning to the depot
	TrafficFuel     uint8 = 0x82 // 加油
	TrafficGas      uint8 = 0x83 // 加气
	TrafficCharge   uint8 = 0x84 // 充电
	TrafficMinor    uint8 = 0x85 // 小修
	TrafficMajor    uint8 = 0x86 // 大修
	TrafficCheck1   uint8 = 0x87 // 一保, first-level maintenance
	TrafficCheck2   uint8 = 0x88 // 二保
	TrafficCheck3   uint8 = 0x89 // 三保
	TrafficDeadhead uint8 = 0x8a // 放空, running empty
	TrafficParked   uint8 = 0x8b // 停场
)

// How much of the route a dispatch order covers.
const (
	DispatchFull    uint8 = 0x01 // 全程, the whole route
	DispatchPartial uint8 = 0x02 // 区间, a section of it
	DispatchSkip    uint8 = 0x03 // 放站, skipping stops
)

// Why a stop event was sent.
const (
	StopArrive uint8 = 0x01 // 到站
	StopLeave  uint8 = 0x02 // 离站
	StopFlow   uint8 = 0x03 // 客流, a passenger count
)

// The kind of place a fixed-point event happened at.
const (
	SiteTerminus  uint8 = 0x00 // 公交首末站
	SiteDepot     uint8 = 0x01 // 停车场
	SiteFuel      uint8 = 0x02 // 加油站
	SiteRepair    uint8 = 0x03 // 维修点
	SiteTurn      uint8 = 0x04 // 拐弯点
	SiteBlackspot uint8 = 0x05 // 安全事故黑点, an accident black spot
)

// What a violation report is about. 0x0C is not a violation at all but the status report a
// platform asked for, and it is the one kind that carries a value without a standard to
// measure it against.
const (
	ViolationSpeeding   uint8 = 0x01 // 超速行车
	ViolationSlow       uint8 = 0x02 // 低速行车
	ViolationDwell      uint8 = 0x03 // 滞站, holding at a stop too long
	ViolationSkipped    uint8 = 0x04 // 甩站, passing a stop without serving it
	ViolationHot        uint8 = 0x05 // 车内温度过高
	ViolationCold       uint8 = 0x06 // 车内温度过低
	ViolationBrake      uint8 = 0x07 // 急刹车
	ViolationAccel      uint8 = 0x08 // 急加速
	ViolationFatigue    uint8 = 0x09 // 疲劳驾驶
	ViolationOverloaded uint8 = 0x0a // 超载
	ViolationOffRoute   uint8 = 0x0b // 越界行驶
	ViolationStatus     uint8 = 0x0c // 报告当前行驶状况, the current driving conditions, on request
	ViolationOverLimit  uint8 = 0x0d // 超速, over the limit item 0xE4 carries
)

// Which end of a shift an attendance report marks, and how it was taken.
const (
	AttendOn      uint8 = 0x01 // 上班
	AttendOff     uint8 = 0x02 // 下班
	AttendCheckIn uint8 = 0x03 // 签到

	AttendByCard   uint8 = 0x01 // 员工卡考勤
	AttendByNumber uint8 = 0x02 // 输工号考勤
)

// What a service registration registers.
const (
	RegisterDeparture uint8 = 0x01 // 发车
	RegisterDepot     uint8 = 0x02 // 进场
)

// What a driver is asking the dispatcher for.
const (
	RequestRoster   uint8 = 0x01 // 请求排班
	RequestHandover uint8 = 0x02 // 请求交班
	RequestFuel     uint8 = 0x03 // 请求加油
	RequestGas      uint8 = 0x04 // 请求加气
	RequestCharge   uint8 = 0x05 // 请求充电
	RequestRepair   uint8 = 0x06 // 请求维修
	RequestCharter  uint8 = 0x07 // 请求包车
	RequestStop     uint8 = 0x08 // 请求终止任务
)

// How a firmware update went.
const (
	UpdateOK         uint8 = 0x01 // 成功
	UpdateNoServer   uint8 = 0x02 // 连接服务器失败
	UpdateNoAuth     uint8 = 0x03 // 验证失败
	UpdateNoDownload uint8 = 0x04 // 下载文件失败
	UpdateBadFile    uint8 = 0x05 // 文件校验错误
	UpdateNotNeeded  uint8 = 0x06 // 无需升级
)

// The equipment a fault report can come from. 0x08 is the passenger counter whose numbers
// StationEvent carries.
const (
	DeviceTerminal   uint8 = 0x01 // 车载信息终端
	DeviceSignBoard  uint8 = 0x02 // 报站显示屏
	DeviceRouteBoard uint8 = 0x03 // 路牌
	DevicePosBoard   uint8 = 0x04 // 车辆运行位置显示牌
	DeviceFarebox    uint8 = 0x05 // 电子收费机
	DeviceCoinbox    uint8 = 0x06 // 投币机
	DeviceMedia      uint8 = 0x07 // 媒体播放机
	DeviceCounter    uint8 = 0x08 // 乘客计数器, the APC
	DevicePriority   uint8 = 0x09 // 车载优先设备
	DeviceGauge      uint8 = 0x10 // 发动机仪表
	DeviceCapture    uint8 = 0x11 // 违章抓拍仪

	AddressTerminal  uint8 = 0x01 // 车载信息终端
	AddressFrontSign uint8 = 0x10 // 报站显示屏前屏, the front sign

	FaultGNSS   uint8 = 0x01 // 卫星定位模块异常
	FaultModem  uint8 = 0x02 // 通信模块异常
	FaultConfig uint8 = 0x03 // 配置文件错误
)

// What a plan change does to the queue.
const (
	PlanAdd    uint8 = 0x01 // 新增排队
	PlanAdjust uint8 = 0x02 // 调整排队
	PlanCancel uint8 = 0x03 // 取消排队
)

// Passenger information: whether it is stored and shown on a loop or shown once for a
// while, how loudly it is shown, and how it moves on the sign.
const (
	InfoPreset  uint8 = 0x01 // 预置信息, stored and cycled
	InfoInstant uint8 = 0x02 // 即时信息, shown for a time

	InfoLow    uint8 = 0x01 // 低优先级
	InfoNormal uint8 = 0x02 // 普通优先级
	InfoHigh   uint8 = 0x03 // 高优先级
	InfoUrgent uint8 = 0x04 // 紧急通知

	ShowDefault    uint8 = 0x01 // 默认方式
	ShowSwitch     uint8 = 0x02 // 换屏, still within a screen, switching beyond one
	ShowScrollUp   uint8 = 0x03 // 自下向上滚动
	ShowScrollLeft uint8 = 0x04 // 自右向左滚动
)
