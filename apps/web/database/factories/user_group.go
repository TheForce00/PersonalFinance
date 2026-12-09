package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var UserGroup = factory.New(func(fake *factory.Faker) models.UserGroup {
	return models.UserGroup{Name: fake.LastName() + " household"}
})
