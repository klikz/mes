package httpapi

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	"mes/internal/backup"
	"mes/internal/config"
	"mes/internal/faceclient"
	"mes/internal/labelprint"
	"mes/internal/live"
	"mes/internal/opflow"
	"mes/internal/printsvc"
	"mes/internal/reports"
	"mes/internal/telegram"
)

type Server struct {
	Cfg     *config.Config
	DB      *pgxpool.Pool
	Loc     *time.Location
	Log     zerolog.Logger
	limiter *loginLimiter
	Print   *printsvc.Service
	Op      *opflow.Service
	Hub     *live.Hub
	Rep     *reports.Service
	Tg      *telegram.Service
	Backup  *backup.Service
	Face    *faceclient.Client
	Version string
	Started time.Time
}

func New(cfg *config.Config, pool *pgxpool.Pool, loc *time.Location, log zerolog.Logger) *Server {
	ps := &printsvc.Service{DB: pool, Loc: loc, Log: log}
	srv := &Server{Cfg: cfg, DB: pool, Loc: loc, Log: log, limiter: newLoginLimiter(), Print: ps,
		Op: opflow.New(pool, loc, log, ps, cfg.PrintBatchMax), Face: faceclient.New(cfg.FaceServiceURL)}
	srv.Rep = &reports.Service{DB: pool, Loc: loc, Org: cfg.OrgName}
	srv.Hub = live.NewHub(srv.liveBuild, time.Duration(cfg.DashboardRefreshSeconds)*time.Second, log)
	srv.Tg = telegram.New(pool, loc, log, srv.Rep, cfg.TelegramBotToken, cfg.TelegramAPIURL)
	srv.Tg.Alerts = srv.alerts
	// holat yoki label o'zgarganda panelga va Telegram skaneriga xabar beriladi
	notify := func() {
		srv.Hub.Poke()
		srv.Tg.Poke()
	}
	srv.Op.Notify = notify
	ps.Notify = notify
	return srv
}

func (s *Server) Router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), cors())

	r.GET("/api/health", s.health)

	api := r.Group("/api")
	api.POST("/auth/login", s.login)
	api.POST("/auth/face", s.faceLogin) // mobil: yuz orqali avtorizatsiya (1:N)
	api.POST("/mobile/settings", s.mobileSettings)
	api.GET("/mobile/lines", s.metaLines) // sozlamalarda liniya tanlash uchun (parol saqlashda tekshiriladi)
	api.GET("/mobile/line-state", s.mobileLineState)
	api.POST("/handover/accept", s.handoverAccept)
	api.POST("/handover/accept-face", s.handoverAcceptFace) // liniya qabul qilish: yuz orqali
	api.POST("/handover/reject", s.handoverReject)

	authed := api.Group("", s.authRequired())
	authed.GET("/auth/me", s.me)

	// Umumiy tanlov ro'yxatlari (har qanday kirgan foydalanuvchi uchun)
	meta := authed.Group("/meta")
	meta.GET("/permissions", s.metaPermissions)
	meta.GET("/config", s.metaConfig)
	meta.GET("/lines", s.metaLines)
	meta.GET("/products", s.metaProducts)
	meta.GET("/downtime-reasons", s.metaDowntimeReasons)
	meta.GET("/faults", s.metaFaults)

	// Foydalanuvchilar
	users := authed.Group("/users")
	users.GET("", s.requirePerm("users", viewLevel), s.usersList)
	users.GET("/:id", s.requirePerm("users", viewLevel), s.userGet)
	users.POST("", s.requirePerm("users", manageLevel), s.userCreate)
	users.PUT("/:id", s.requirePerm("users", manageLevel), s.userUpdate)
	// Yuz rasmlari (mobil yuz bilan kirish uchun, 1-5 ta)
	users.GET("/:id/faces", s.requirePerm("users", viewLevel), s.userFacesList)
	users.POST("/:id/faces", s.requirePerm("users", manageLevel), s.userFaceCreate)
	users.DELETE("/:id/faces/:faceId", s.requirePerm("users", manageLevel), s.userFaceDelete)

	// Liniyalar
	lines := authed.Group("/lines")
	lines.GET("", s.requirePerm("lines", viewLevel), s.linesList)
	lines.POST("", s.requirePerm("lines", manageLevel), s.lineCreate)
	lines.PUT("/:id", s.requirePerm("lines", manageLevel), s.lineUpdate)
	lines.POST("/:id/archive", s.requirePerm("lines", manageLevel), s.lineArchive)

	// Smenalar
	shifts := authed.Group("/shifts")
	shifts.GET("", s.requirePerm("shifts", viewLevel), s.shiftsGet)
	shifts.GET("/current", s.shiftCurrent)
	shifts.POST("/schedule", s.requirePerm("shifts", manageLevel), s.shiftScheduleSave)
	shifts.DELETE("/schedule/:date", s.requirePerm("shifts", manageLevel), s.shiftScheduleDelete)

	// Modellar
	products := authed.Group("/products")
	products.GET("", s.requirePerm("products", viewLevel), s.productsList)
	products.POST("", s.requirePerm("products", manageLevel), s.productCreate)
	products.PUT("/:id", s.requirePerm("products", manageLevel), s.productUpdate)
	products.DELETE("/:id", s.requirePerm("products", manageLevel), s.productDelete)
	products.GET("/export", s.requirePerm("products", viewLevel), s.productsExport)
	products.GET("/import-template", s.requirePerm("products", viewLevel), s.productsTemplate)
	products.POST("/import", s.requirePerm("products", manageLevel), s.productsImport)

	// Jonli panel (dashboard huquqi): HTTP va WebSocket
	dash := authed.Group("/dashboard", s.requirePerm("dashboard", viewLevel))
	dash.GET("", s.dashboardGet)
	dash.GET("/lines/:id", s.dashboardLine)
	// TV kalitlari: yaratish/bekor qilish "dashboard: Boshqarish" huquqi bilan
	dash.GET("/tv-tokens", s.requirePerm("dashboard", manageLevel), s.tvTokensList)
	dash.POST("/tv-tokens", s.requirePerm("dashboard", manageLevel), s.tvTokenCreate)
	dash.DELETE("/tv-tokens/:id", s.requirePerm("dashboard", manageLevel), s.tvTokenRevoke)
	api.GET("/live", tokenFromQuery(), s.authRequired(), s.requirePerm("dashboard", viewLevel), s.liveWS)

	// Hisobotlar (reports huquqi); label bekor qilish / qayta chop etish alohida amal huquqlari bilan
	rp := authed.Group("/reports")
	rp.GET("/options", s.requirePerm("reports", viewLevel), s.reportOptions)
	rp.GET("/:name", s.requirePerm("reports", viewLevel), s.reportGet)
	rp.GET("/:name/export", s.requirePerm("reports", viewLevel), s.reportExport)
	rp.POST("/labels/:id/void", s.requirePerm("reports", viewLevel), s.requirePerm("labels.void", manageLevel), s.labelVoid)
	rp.POST("/labels/:id/reprint", s.requirePerm("reports", viewLevel), s.requirePerm("labels.reprint", manageLevel), s.labelReprint)

	// Tizim holati va zaxira nusxa (faqat superadmin)
	sys := authed.Group("/system", s.superOnly())
	sys.GET("/status", s.systemStatus)
	sys.POST("/backup", s.systemBackup)

	// Telegram (telegram huquqi)
	tg := authed.Group("/telegram")
	tg.GET("/status", s.requirePerm("telegram", viewLevel), s.tgStatus)
	tg.GET("/chats", s.requirePerm("telegram", viewLevel), s.tgChats)
	tg.GET("/outbox", s.requirePerm("telegram", viewLevel), s.tgOutbox)
	tg.PUT("/chats/:id", s.requirePerm("telegram", manageLevel), s.tgChatUpdate)
	tg.POST("/chats/:id/test", s.requirePerm("telegram", manageLevel), s.tgChatTest)
	tg.DELETE("/chats/:id", s.requirePerm("telegram", manageLevel), s.tgChatDelete)

	// Operator jarayoni (mobil ilova): faqat "mobile" huquqi va liniyaga ruxsati (user_lines) bor foydalanuvchi
	op := authed.Group("/operator", s.requirePerm("mobile", viewLevel))
	op.GET("/state", s.opState)
	op.GET("/print/jobs/:id", s.opPrintJob)
	opw := op.Group("", s.idempotent())
	opw.POST("/session/start", s.opSessionStart)
	opw.POST("/session/finish", s.opSessionFinish)
	opw.POST("/runs/start", s.opRunStart)
	opw.POST("/runs/finish", s.opRunFinish)
	opw.POST("/downtimes/start", s.opDowntimeStart)
	opw.POST("/downtimes/reason", s.opDowntimeReason)
	opw.POST("/downtimes/resume", s.opDowntimeResume)
	opw.POST("/print", s.opPrint)
	opw.POST("/reprint", s.opReprint)
	opw.POST("/handover/start", s.opHandoverStart)
	opw.POST("/handover/cancel", s.opHandoverCancel)
	opw.POST("/handover/equipment", s.opHandoverEquipment)

	// Rahbar: majburan yopish va uskuna holatini o'zgartirish (handover.force)
	sup := authed.Group("/supervisor", s.requirePerm("handover.force", manageLevel))
	sup.POST("/lines/:id/force-close", s.supForceClose)
	sup.POST("/lines/:id/handover/cancel", s.supHandoverCancel)
	sup.POST("/lines/:id/handover/equipment", s.supHandoverEquipment)

	// Label shablonlari
	tpl := authed.Group("/label-templates")
	tpl.GET("", s.requirePerm("label-templates", viewLevel), s.templatesList)
	tpl.GET("/bindings", s.requirePerm("label-templates", viewLevel), s.templateBindings)
	tpl.GET("/:id", s.requirePerm("label-templates", viewLevel), s.templateGet)
	tpl.POST("", s.requirePerm("label-templates", manageLevel), s.templateCreate)
	tpl.PUT("/:id", s.requirePerm("label-templates", manageLevel), s.templateUpdate)
	tpl.POST("/:id/copy", s.requirePerm("label-templates", manageLevel), s.templateCopy)
	tpl.DELETE("/:id", s.requirePerm("label-templates", manageLevel), s.templateDelete)
	tpl.POST("/preview", s.requirePerm("label-templates", viewLevel), s.templatePreview)
	tpl.POST("/images", s.requirePerm("label-templates", manageLevel), s.templateImageUpload)
	r.Static("/uploads/labels", labelprint.UploadDir)

	// Printerlar (liniya -> printer -> shablon bog'lamalari)
	pr := authed.Group("/printers")
	pr.GET("", s.requirePerm("printers", viewLevel), s.printersList)
	pr.GET("/windows", s.requirePerm("printers", viewLevel), s.printersWindows)
	pr.POST("", s.requirePerm("printers", manageLevel), s.printerCreate)
	pr.PUT("/:id", s.requirePerm("printers", manageLevel), s.printerUpdate)
	pr.DELETE("/:id", s.requirePerm("printers", manageLevel), s.printerDelete)
	pr.POST("/test", s.requirePerm("printers", manageLevel), s.printerTest)
	pr.POST("/:id/test", s.requirePerm("printers", manageLevel), s.printerTest)

	// Reja
	plans := authed.Group("/plans")
	plans.GET("/month", s.requirePerm("plans", viewLevel), s.planMonthGet)
	plans.GET("/export", s.requirePerm("plans", viewLevel), s.planExport)
	plans.PUT("/cell", s.requirePerm("plans", manageLevel), s.planCellSave)
	plans.PUT("/overplan", s.requirePerm("plans", manageLevel), s.planOverplan)
	plans.POST("/import", s.requirePerm("plans", manageLevel), s.planImport)
	plans.POST("/lock", s.requirePerm("plans.lock", manageLevel), s.planLock)

	// To'xtalish sabablari
	dt := authed.Group("/downtime")
	dt.GET("/categories", s.requirePerm("downtime-reasons", viewLevel), s.downtimeCategoriesList)
	dt.POST("/categories", s.requirePerm("downtime-reasons", manageLevel), s.downtimeCategoryCreate)
	dt.PUT("/categories/:id", s.requirePerm("downtime-reasons", manageLevel), s.downtimeCategoryUpdate)
	dt.DELETE("/categories/:id", s.requirePerm("downtime-reasons", manageLevel), s.downtimeCategoryDelete)
	dt.POST("/reasons", s.requirePerm("downtime-reasons", manageLevel), s.downtimeReasonCreate)
	dt.GET("/faults", s.requirePerm("downtime-reasons", viewLevel), s.faultsList)
	dt.POST("/faults", s.requirePerm("downtime-reasons", manageLevel), s.faultCreate)
	dt.PUT("/faults/:id", s.requirePerm("downtime-reasons", manageLevel), s.faultUpdate)
	dt.PUT("/reasons/:id", s.requirePerm("downtime-reasons", manageLevel), s.downtimeReasonUpdate)
	dt.DELETE("/reasons/:id", s.requirePerm("downtime-reasons", manageLevel), s.downtimeReasonDelete)

	s.serveWeb(r)
	return r
}

// serveWeb qurilgan veb-ilovani (web/dist) topsa, SPA sifatida tarqatadi.
func (s *Server) serveWeb(r *gin.Engine) {
	dir := ""
	for _, rel := range []string{"web/dist", "../web/dist", "../../web/dist", "../../../web/dist"} {
		if st, err := os.Stat(filepath.Join(rel, "index.html")); err == nil && !st.IsDir() {
			dir = rel
			break
		}
	}
	if dir == "" {
		return
	}
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "Topilmadi"})
			return
		}
		p := filepath.Join(dir, filepath.Clean("/"+c.Request.URL.Path))
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			c.File(p)
			return
		}
		c.File(filepath.Join(dir, "index.html"))
	})
}
