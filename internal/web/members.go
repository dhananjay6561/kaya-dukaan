package web

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

// member is a shop member as the dashboard gets it: the number masked like on WhatsApp.
type member struct {
	ID        int64     `json:"id"`
	Role      string    `json:"role"`
	Name      string    `json:"name,omitempty"`
	Phone     string    `json:"phone"`
	AddedBy   *int64    `json:"added_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Server) memberList(ctx context.Context, shop *store.Shop) ([]member, error) {
	list, err := s.Store.Members(ctx, shop.ID)
	if err != nil {
		return nil, err
	}
	out := make([]member, 0, len(list))
	for _, m := range list {
		v := member{ID: m.ID, Role: m.Role, Phone: store.MaskPhone(m.Phone), AddedBy: m.AddedBy, CreatedAt: m.CreatedAt}
		if m.IsOwner() {
			v.Name = shop.OwnerName
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Server) members(w http.ResponseWriter, r *http.Request) {
	id, ok := s.shopID(w, r)
	if !ok {
		return
	}
	shop, err := s.Store.Shop(r.Context(), id)
	if err != nil || shop == nil {
		fail(w, http.StatusNotFound, "no_shop", "shop not found")
		return
	}
	list, err := s.memberList(r.Context(), shop)
	if err != nil {
		fail(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// removeMember takes a helper out of the shop, as "98xxxx12 ko hatao" does on WhatsApp. The owner
// cannot be removed.
func (s *Server) removeMember(w http.ResponseWriter, r *http.Request) {
	id, ok := s.shopID(w, r)
	if !ok {
		return
	}
	memberID, err := strconv.ParseInt(r.PathValue("memberId"), 10, 64)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_member", "member id must be a number")
		return
	}
	ctx := r.Context()
	if s.settingsOff(ctx, w, id) {
		return
	}
	list, err := s.Store.Members(ctx, id)
	if err != nil {
		fail(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	var owner, helper *store.Member
	for i := range list {
		switch {
		case list[i].IsOwner():
			owner = &list[i]
		case list[i].ID == memberID:
			helper = &list[i]
		}
	}
	if helper == nil {
		fail(w, http.StatusNotFound, "no_helper", "no helper with that id in this shop")
		return
	}
	if err := s.Store.RemoveMember(ctx, id, memberID); err != nil {
		fail(w, http.StatusNotFound, "no_helper", "no helper with that id in this shop")
		return
	}
	masked := store.MaskPhone(helper.Phone)
	var by *int64
	if owner != nil {
		by = &owner.ID
	}
	if err := s.Store.RecordAction(ctx, id, "helper", "Helper hataya: "+masked, "shop_members", memberID, by); err != nil {
		s.Log.Warn("remove helper", "shop", id, "err", err)
	}
	s.Notify(id)
	writeJSON(w, http.StatusOK, map[string]any{"removed": member{ID: helper.ID, Role: helper.Role, Phone: masked, AddedBy: helper.AddedBy, CreatedAt: helper.CreatedAt}})
}
