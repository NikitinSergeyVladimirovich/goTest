package httpserver

import (
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"test-backend-NikitinSergeyVladimirovich/internal/config"
	"test-backend-NikitinSergeyVladimirovich/internal/service"
	"test-backend-NikitinSergeyVladimirovich/internal/store"
)

func NewRouter(cfg config.Config, st *store.Store, slotSvc *service.SlotService, bookingSvc *service.BookingService) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)

	r.Get("/", root)
	r.Get("/_info", info)

	authDeps := &AuthDeps{Cfg: cfg, Store: st}
	r.Post("/dummyLogin", authDeps.dummyLogin)
	r.Post("/register", authDeps.register)
	r.Post("/login", authDeps.login)

	roomDeps := &RoomDeps{Store: st, SlotSvc: slotSvc}
	bookingDeps := &BookingDeps{Store: st, BookingSvc: bookingSvc}

	jwt := JWTAuth(cfg.JWTSecret)
	r.Route("/rooms", func(r chi.Router) {
		r.Use(jwt)
		r.Get("/list", roomDeps.listRooms)
		r.Post("/create", roomDeps.createRoom)
		r.Post("/{roomId}/schedule/create", roomDeps.createSchedule)
		r.Get("/{roomId}/slots/list", roomDeps.listSlots)
	})
	r.Route("/bookings", func(r chi.Router) {
		r.Use(jwt)
		r.Post("/create", bookingDeps.create)
		r.Get("/list", bookingDeps.listAll)
		r.Get("/my", bookingDeps.my)
		r.Post("/{bookingId}/cancel", bookingDeps.cancel)
	})

	return r
}
