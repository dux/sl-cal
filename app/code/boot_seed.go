package code

import (
	"context"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/dux/sl-cal/lux"
)

// seedTaskCount is how many tasks the seed keeps in each demo owner's space.
const seedTaskCount = 100

// seedUsers sign in on every seed and share each demo owner's space. The first has no name: their
// first AuthCog sign-in fills it in.
var seedUsers = []lux.Profile{
	{Email: "rejotl@gmail.com"},
	{Email: "ana@example.com", Name: "Ana Friend"},
	{Email: "ivan@example.com", Name: "Ivan"},
	{Email: "luka@example.com", Name: "Luka"},
	{Email: "slobodanloncarevic@gmail.com", Name: "Slobodan Loncarevic"},
}

// seedSpaceOwners are the seed users whose own space the seed fills.
var seedSpaceOwners = []string{"rejotl@gmail.com", "slobodanloncarevic@gmail.com"}

// seedSpread is where the seed's tasks fall: count, first and last day as offsets from today;
// dated false is the tasks without a date. The counts add up to seedTaskCount.
var seedSpread = []struct {
	count, from, to int
	dated           bool
}{
	{20, -14, -2, true}, // past
	{10, -1, -1, true},  // yesterday
	{20, 0, 0, true},    // today
	{20, 1, 1, true},    // tomorrow
	{25, 2, 30, true},   // future
	{5, 0, 0, false},    // no date
}

var seedNames = []string{
	"Call the bank", "Send the invoice", "Plan the sprint", "Dentist appointment", "Review the pull request",
	"Buy groceries", "Pay the electricity bill", "Book flights", "Team standup", "Write the monthly report",
	"Renew car insurance", "Pick up the kids", "Update the roadmap", "Clean the garage", "Gym session",
	"Prepare the client demo", "Fix the login bug", "Order printer paper", "Lunch with Ana", "Water the plants",
	"Backup the laptop", "Read the design doc", "Interview a candidate", "Doctor checkup", "File the tax return",
	"Birthday gift for mom", "Repair the bike", "Quarterly planning", "Reply to the landlord", "Cancel the old subscription",
	"Draft the newsletter", "Visit grandparents", "Book a haircut", "Release version 2.1", "Clean up the backlog",
	"Organize the photos", "Meet the accountant", "Order new glasses", "Prepare the workshop", "Car service",
	"Update the website copy", "Plan the weekend trip", "Return the library books", "Sign the contract", "Yoga class",
	"Write the blog post", "Check the server logs", "Parent-teacher meeting", "Buy concert tickets", "Defrost the freezer",
}

var seedTags = []string{"work", "home", "finance", "family", "health"}

// seed is the OnSeed step (bin/app seed, refused in production): the seedUsers, and each demo
// owner's own space shared with all of them and topped up to seedTaskCount tasks around today, so
// AuthCog or `?uref=rejotl@gmail.com` signs in to one. A space that has that many gets none.
func seed(ctx context.Context, app *lux.App) error {
	sys := lux.AsSystem(app.NewCtx(ctx))
	users := make([]*User, len(seedUsers))
	for i, p := range seedUsers {
		u, err := signIn(sys, p)
		if err != nil {
			return err
		}
		users[i] = u
	}
	return lux.Tx(sys, func(c *lux.Ctx) error {
		for _, u := range users {
			if slices.Contains(seedSpaceOwners, u.Email) {
				if err := seedSpace(c, u, users); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// seedSpace shares owner's own space with users and tops it up to seedTaskCount tasks.
func seedSpace(c *lux.Ctx, owner *User, users []*User) error {
	space, err := defaultSpace(c, owner.Ref)
	if err != nil {
		return err
	}
	have, err := lux.Select[Task](c).Where("space_ref = ?", space.Ref).Count()
	if err != nil {
		return err
	}
	joined := len(space.UserRefs)
	for _, u := range users {
		if !slices.Contains(space.UserRefs, u.Ref) {
			space.UserRefs = append(space.UserRefs, u.Ref)
		}
	}
	if len(space.UserRefs) != joined {
		if err := c.Update(space); err != nil {
			return err
		}
	}
	if have >= seedTaskCount {
		return nil
	}
	for _, t := range seedTasks(time.Now().UTC().Truncate(24*time.Hour), users)[have:] {
		t.SpaceRef = space.Ref
		if err := c.Create(t); err != nil {
			return err
		}
	}
	return nil
}

// seedTasks are the seed's tasks around today as seedSpread places them, the same on every run:
// past ones mostly done, today's partly in progress, two in three assigned to one or two users.
func seedTasks(today time.Time, users []*User) []*Task {
	r := rand.New(rand.NewPCG(1, 2))
	tasks := make([]*Task, 0, seedTaskCount)
	for _, s := range seedSpread {
		for range s.count {
			t := &Task{Name: seedNames[len(tasks)%len(seedNames)], PriorityID: 2}
			switch r.IntN(10) {
			case 0, 1:
				t.PriorityID = 3
			case 2:
				t.PriorityID = 1
			}
			if r.IntN(2) == 0 {
				t.Tags = []string{seedTags[r.IntN(len(seedTags))]}
			}
			if r.IntN(3) > 0 {
				for _, i := range r.Perm(len(users))[:1+r.IntN(2)] {
					t.UserRefs = append(t.UserRefs, users[i].Ref)
				}
			}
			if s.dated {
				// 08:00 to 17:00 UTC, so a European time zone sees the same day
				at := today.AddDate(0, 0, s.from+r.IntN(s.to-s.from+1)).Add(time.Duration(8+r.IntN(10)) * time.Hour)
				switch r.IntN(3) {
				case 0:
					t.StartAt = &at // lasts taskDuration
				case 1:
					t.EndAt = &at
				default:
					end := at.Add(time.Duration(1+r.IntN(3)) * time.Hour)
					t.StartAt, t.EndAt = &at, &end
				}
			}
			switch {
			case s.dated && s.to < 0 && r.IntN(10) < 7:
				t.StatusSID = "done"
			case s.dated && s.from == 0 && s.to == 0 && r.IntN(10) < 3:
				t.StatusSID = "doing"
			}
			tasks = append(tasks, t)
		}
	}
	return tasks
}
