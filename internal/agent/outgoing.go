package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

// Messages from Kaya's number to customers and distributors. They have never heard of Kaya, so
// each one says which shop it is from and that a reply here reaches the shop. The owner's own
// number never goes out. They are in Hinglish, which reads for anyone the shop deals with.

const recentLines = 4

// sentFor is who a message to a customer or distributor is sent for.
type sentFor struct {
	shop, owner string
}

func newSentFor(shop *store.Shop) sentFor {
	f := sentFor{shop: shop.Name, owner: shop.OwnerName}
	if f.shop == "" {
		f.shop = "Dukaan"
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
// themselves: their reply to this number goes to their own shop, so they are told to talk to the
// shop instead.
func (f sentFor) footer(replyHere bool) string {
	end := "Yahin jawab denge to dukaan tak pahunch jayega."
	if !replyHere {
		end = "Jawab dena ho to seedha dukaan se baat kijiye."
	}
	return fmt.Sprintf("_Ye message Kaya ne %s ki taraf se apne aap bheja hai. %s_", f.shop, end)
}

// repliesReach reports whether a reply from phone to Kaya's number would reach the shop: not when
// phone is a member of a shop, whose messages are always that shop's.
func (a *Agent) repliesReach(ctx context.Context, phone string) bool {
	member, err := a.Store.IsMember(ctx, phone)
	if err != nil {
		a.Log.Warn("is the recipient a member", "err", err)
		return false
	}
	return !member
}

// lastFour is ", …0002" for a saved number, so the owner sees where a reminder goes before saying
// haan; "" with no number. It is shown, never spoken.
func lastFour(phone string) string {
	d := []rune(strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, phone))
	if len(d) < 4 {
		return ""
	}
	return ", …" + string(d[len(d)-4:])
}

// endsIn is " (…0002)" for a saved number, "" with none.
func endsIn(phone string) string {
	if l := lastFour(phone); l != "" {
		return " (" + strings.TrimPrefix(l, ", ") + ")"
	}
	return ""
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

// reminderText is a payment reminder: the shop's name and the total due, and only once the
// customer has replied to Kaya's number, the last few khata lines (newest first in recent, one more
// than shown when there are older ones).
func reminderText(f sentFor, c *store.Customer, recent []store.Entry, replyHere bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Namaste %s,\n*%s* se ek chhoti si yaad: aapka *%s* baaki hai.\n", c.Name, f.shop, rupees(c.Balance))
	if len(recent) > 0 && c.Replied {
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
