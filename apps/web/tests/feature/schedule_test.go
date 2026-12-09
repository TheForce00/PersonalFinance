package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"
	"go.laravel.com/schedule"

	"app/commands"
	"app/jobs"
	"app/models"
	"app/tests"
)

func TestScheduledSyncDispatchesActiveItemsInCurrentEnv(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	owner, group := createOwner(t, client)
	active := createItem(client, owner, group)
	createItem(client, owner, group, func(i *models.PlaidItem) { i.Status = models.ItemLoginRequired })
	createItem(client, owner, group, func(i *models.PlaidItem) { i.Environment = "production" })

	if err := commands.DispatchPlaidSyncs(client.Context()); err != nil {
		t.Fatal(err)
	}

	queued.AssertPushedTimes[jobs.SyncItem](1)
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncItem]) bool { return job.Job.PlaidItemID == active.ID })
}

func TestScheduledSyncCoversEveryGroup(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	first := newSyncItem(t, client)
	second := newSyncItem(t, client)

	if err := commands.DispatchPlaidSyncs(client.Context()); err != nil {
		t.Fatal(err)
	}

	queued.AssertPushedTimes[jobs.SyncItem](2)
	for _, item := range []models.PlaidItem{first, second} {
		queued.AssertPushed(func(job queuetest.Job[jobs.SyncItem]) bool { return job.Job.PlaidItemID == item.ID })
	}
}

func TestScheduledSyncWithoutPlaidEnvDispatchesNothing(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"PLAID_ENV": "staging"}))
	queued := queuetest.New(client)
	newSyncItem(t, client)

	if err := commands.DispatchPlaidSyncs(client.Context()); err != nil {
		t.Fatal(err)
	}

	queued.AssertNothingPushed()
}

func TestScheduleRunsPlaidSyncEveryFourHoursWithoutOverlapping(t *testing.T) {
	client := tests.New(t)
	s := schedule.New(schedule.Config{Cache: cache.New(cache.NewMemoryStore(), "")})
	commands.Schedule(client.Context(), s)

	tasks, err := s.List(client.Context(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range tasks {
		if task.Name == "plaid-sync" {
			if task.Expression != "0 */4 * * *" || !task.WithoutOverlapping {
				t.Errorf("plaid-sync = %q, without overlapping %v", task.Expression, task.WithoutOverlapping)
			}

			return
		}
	}
	t.Errorf("no plaid-sync task in %+v", tasks)
}
