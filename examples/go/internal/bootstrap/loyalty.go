package bootstrap

import (
	"context"

	customerspublished "example.com/shop/internal/modules/customers/application/ports/published"
	loyaltyinteractors "example.com/shop/internal/modules/loyalty/application/interactors"
	loyaltyoutput "example.com/shop/internal/modules/loyalty/application/ports/output"
	loyaltycontrollers "example.com/shop/internal/modules/loyalty/infrastructure/controllers"
	loyaltygateways "example.com/shop/internal/modules/loyalty/infrastructure/gateways"
	loyaltysubscribers "example.com/shop/internal/modules/loyalty/infrastructure/subscribers"
	orderspublished "example.com/shop/internal/modules/orders/application/ports/published"
	"example.com/shop/internal/platform/db"
	"example.com/shop/internal/platform/events"
)

var loyaltyMigrations = db.Migration{Module: "loyalty", Files: loyaltygateways.Migrations}

// composeLoyalty needs nothing from another module: loyalty only REACTS to the events customers and orders publish.
// It subscribes its subscribers to the bus and returns its controller.
func composeLoyalty(awards loyaltyoutput.AwardRepository, bus *events.Bus) *loyaltycontrollers.GetPoints {
	customerRegistered := loyaltysubscribers.NewCustomerRegistered(loyaltyinteractors.NewAwardWelcomeBonus(awards))
	bus.Subscribe(customerspublished.CustomerRegisteredV1Type, func(ctx context.Context, e events.Event) error {
		return customerRegistered.Handle(ctx, e.(customerspublished.CustomerRegisteredV1))
	})
	orderPlaced := loyaltysubscribers.NewOrderPlaced(loyaltyinteractors.NewAwardPoints(awards))
	bus.Subscribe(orderspublished.OrderPlacedV1Type, func(ctx context.Context, e events.Event) error {
		return orderPlaced.Handle(ctx, e.(orderspublished.OrderPlacedV1))
	})
	return loyaltycontrollers.NewGetPoints(loyaltyinteractors.NewGetPoints(awards))
}
