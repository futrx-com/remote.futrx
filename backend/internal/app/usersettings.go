package app

import usersettingstransport "github.com/futrx-com/remote.futrx.com/internal/modules/usersettings/transport"

// newUserSettingsRoutes returns the user settings routes.
func newUserSettingsRoutes(deps Dependencies) *usersettingstransport.Handler {
	return usersettingstransport.New(deps.Services.UserSettings)
}
