package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

// Messages from Kaya's number to customers and distributors. They have never heard of Kaya, so
// each one says which shop it is from, who runs it, the owner's own number, and that a reply here
// reaches the shop. They are in Hinglish, which reads for anyone the shop deals with.

const recentLines = 4

// sentFor is who a message to a customer or distributor is sent for.
type sentFor struct {
	shop, owner, phone string
}

func (a *Agent) sentFor(ctx context.Context, shop *store.Shop) sentFor {
	f := sentFor{shop: shop.Name, owner: shop.OwnerName}
	if f.shop == "" {
		f.shop = "Aapki dukaan"
	}
	owner, err := a.Store.Owner(ctx, shop.ID)
	if err != nil {
		a.Log.Warn("owner number for an outgoing message", "shop", shop.ID, "err", err)
	}
	if owner != nil && !strings.HasPrefix(owner.Phone, "web-") {
		f.phone = owner.Phone
	}
	return f
}

func (f sentFor) from() string {
	if f.owner != "" {
		return fmt.Sprintf("*%s* (%s)", f.shop, f.owner)
	}
	return "*" + f.shop + "*"
}

// footer ends the message. replyHere is false for someone who runs or helps in a shop on Kaya
// themselves: their reply to this number goes to their own shop, so they are told to write to the
// shop's number instead.
func (f sentFor) footer(replyHere bool) string {
	var b strings.Builder
	if f.phone != "" {
		fmt.Fprintf(&b, "Dukaan ka number: %s\n", showPhone(f.phone))
	}
	fmt.Fprintf(&b, "_Ye message Kaya ne %s ki taraf se apne aap bheja hai. ", f.shop)
	switch {
	case replyHere:
		b.WriteString("Yahin jawab denge to dukaan tak pahunch jayega._")
	case f.phone != "":
		b.WriteString("Jawab dena ho to dukaan ke number par likhiye._")
	default:
		b.WriteString("Jawab dena ho to seedha dukaan se baat kijiye._")
	}
	return b.String()
}

// repliesReach reports whether a reply from phone to Kaya's number would reach the shop: not when
// phone is a member of a shop, whose messages are always that shop's.
func (a *Agent) repliesReach(ctx context.Context, phone string) bool {
	_, m, err := a.Store.MemberByPhone(ctx, phone)
	if err != nil {
		a.Log.Warn("is the recipient a member", "err", err)
		return false
	}
	return m == nil
}

// showPhone writes 919811110001 as +91 98111 10001.
func showPhone(phone string) string {
	var d []byte
	for i := 0; i < len(phone); i++ {
		if phone[i] >= '0' && phone[i] <= '9' {
			d = append(d, phone[i])
		}
	}
	s := string(d)
	switch {
	case len(s) == 12 && strings.HasPrefix(s, "91"):
		return "+91 " + s[2:7] + " " + s[7:]
	case len(s) == 10:
		return "+91 " + s[:5] + " " + s[5:]
	}
	return "+" + s
}

// reminderText is a payment reminder with the last few khata lines (newest first in recent, one
// more than shown when there are older ones) and the total.
func reminderText(f sentFor, c *store.Customer, recent []store.Entry, replyHere bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Namaste %s,\n%s se ek chhoti si yaad: aapka *%s* baaki hai.\n", c.Name, f.from(), rupees(c.Balance))
	if len(recent) > 0 {
		b.WriteString("\nHaal ka hisaab:\n")
		if len(recent) > recentLines {
			recent = recent[:recentLines]
			b.WriteString("…\n")
		}
		for _, e := range slices.Backward(recent) {
			fmt.Fprintf(&b, "• %s: %s %s\n", shortDate(e.CreatedAt), kindWord(e.Kind).hi, rupees(e.Amount))
		}
		fmt.Fprintf(&b, "Kul baaki: *%s*\n", rupees(c.Balance))
	}
	b.WriteString("\nJab suvidha ho, chuka dijiye. Dhanyavaad!\n\n")
	b.WriteString(f.footer(replyHere))
	return b.String()
}

func orderText(f sentFor, distributor string, lines []string, replyHere bool) string {
	return fmt.Sprintf("Namaste %s ji,\n%s se naya order:\n%s\nKripya jaldi bhej dijiye. Dhanyavaad!\n\n%s",
		distributor, f.from(), strings.Join(lines, "\n"), f.footer(replyHere))
}

func cancelText(f sentFor, o *store.OrderInfo, replyHere bool) string {
	return fmt.Sprintf("Namaste %s ji,\n%s ka pichla order cancel hai: %s, %d %s. Kripya na bhejein. Dhanyavaad!\n\n%s",
		o.Distributor, f.from(), o.Product, o.Qty, o.Unit, f.footer(replyHere))
}
