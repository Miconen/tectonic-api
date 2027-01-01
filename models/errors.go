package models

import (
	"net/http"
)

type APIV1Error interface {
	Message() string
	Status() int
	Code() uint
}

func (e APIV1ErrorCode) Code() uint      { return uint(e) }
func (e APIV1ErrorCode) Message() string { return e.String() }

//go:generate go tool stringer -type=APIV1ErrorCode -linecomment -output=errors_string.go
type APIV1ErrorCode uint

// Request-based errors
const (
	ERROR_WRONG_PARAMS       APIV1ErrorCode = iota // Params are malformated, please check docs for example on how to send the request
	ERROR_WRONG_BODY                               // Body is malformated, please check docs for example on how to send the request
	ERROR_VALIDATION_FAILED                        // Request validation failed
	ERROR_INVALID_TOKEN                            // Your token is invalid
	ERROR_INSUFFICIENT_SCOPE                       // Your token does not have permission to perform this operation
	ERROR_API_RATE_LIMITED                         // Too many requests to Tectonic API
)

// Model-based errors
const (
	ERROR_GUILD_NOT_FOUND APIV1ErrorCode = 1000 + iota // Guild not found
	ERROR_GUILD_EXISTS                                 // Guild already exists

	ERROR_BOSS_NOT_FOUND // Boss not found
	ERROR_BOSS_EXISTS    // Boss already exists

	ERROR_CATEGORY_NOT_FOUND // Category not found
	ERROR_CATEGORY_EXISTS    // Category already exists

	ERROR_RSN_NOT_FOUND // RSN not found
	ERROR_RSN_EXISTS    // RSN is already associated to a user

	ERROR_TIME_NOT_FOUND   // Time not found
	ERROR_TIME_EXISTS      // Time already exists
	ERROR_RECORD_NOT_FOUND // Record not found
	ERROR_RECORD_EXISTS    // Record already exists

	ERROR_USER_NOT_FOUND // User not found
	ERROR_USER_EXISTS    // User already exists

	ERROR_WOMID_NOT_FOUND // Wom Id not found
	ERROR_WOMID_EXISTS    // Wom Id already associated do an RSN

	ERROR_PARTICIPATION_NOT_FOUND // User not found in event
	ERROR_PARTICIPATION_EXISTS    // User already registered in the event

	ERROR_GUILD_BOSS_NOT_FOUND // Guild doesn't have this boss registered
	ERROR_GUILD_BOSS_EXISTS    // Guild already have this boss registered

	ERROR_GUILD_CATEGORY_NOT_FOUND // Guild doesn't have this category registered
	ERROR_GUILD_CATEGORY_EXISTS    // Guild already have this category registered

	ERROR_TEAM_NOT_FOUND // User has not participated in the run
	ERROR_TEAM_EXISTS    // User already associated to this run

	ERROR_EVENT_NOT_FOUND // Event not found
	ERROR_EVENT_EXISTS    // Event already exists

	ERROR_ACHIEVEMENT_NOT_FOUND // Achievement not found
	ERROR_ACHIEVEMENT_EXISTS    // Achievement already exists

	ERROR_USER_ACHIEVEMENT_NOT_FOUND // User doesn't have this achievement
	ERROR_USER_ACHIEVEMENT_EXISTS    // User already has this achievement

	ERROR_POINT_SOURCE_NOT_FOUND // Point source not found
	ERROR_POINT_SOURCE_EXISTS    // Point source already exists

	ERROR_COMBAT_ACHIEVEMENT_NOT_FOUND // Combat achievement not found
	ERROR_COMBAT_ACHIEVEMENT_EXISTS    // Combat achievement already exists

	ERROR_GUILD_RANK_NOT_FOUND // Guild rank not found
	ERROR_GUILD_RANK_EXISTS    // Guild rank already exists

	ERROR_WOM_USER_NOT_FOUND        // Wise Old Man user not found or isn't tracked
	ERROR_WOM_COMPETITION_NOT_FOUND // Wise Old Man competition not found

	ERROR_POINTS_ALREADY_GIVEN // Points were already given to these members for this competition or event

	ERROR_GUILD_WOM_GROUP_NOT_SET      // Guild has no Wise Old Man group ID set
	ERROR_WOM_COMPETITION_NOT_FINISHED // Wise Old Man competition hasn't finished yet
	ERROR_WOM_GROUP_NOT_FOUND          // Wise Old Man group not found

	ERROR_TEAM_SIZE_WRONG // The team doesn't have the number of members this boss takes

	ERROR_REQUEST_NOT_FOUND // Request not found
	ERROR_REQUEST_RESOLVED  // Request was already approved or denied
	ERROR_CA_ALREADY_DONE   // Every member has already completed this combat achievement
)

// Server errors
const (
	ERROR_API_UNAVAILABLE  APIV1ErrorCode = 2000 + iota // Something's wrong with the API, please try again later
	ERROR_API_DEAD                                      // Server broke, contact us if you see this error
	ERROR_WOM_UNAVAILABLE                               // Wise old man is unavaliable, please try again later
	ERROR_WOM_RATE_LIMITED                              // Wise Old Man rate limited
)

const untreated APIV1ErrorCode = 10000 // Some error happened but left untreated, please file an issue here: https://github.com/Miconen/tectonic-api/issues/new

func (e APIV1ErrorCode) Status() int {
	switch e {
	case ERROR_INVALID_TOKEN:
		return http.StatusUnauthorized
	case ERROR_INSUFFICIENT_SCOPE:
		return http.StatusForbidden
	case ERROR_WOM_UNAVAILABLE:
		return http.StatusServiceUnavailable
	case ERROR_API_UNAVAILABLE, ERROR_API_DEAD:
		return http.StatusInternalServerError
	case ERROR_WRONG_BODY, ERROR_WRONG_PARAMS, ERROR_VALIDATION_FAILED, ERROR_TEAM_SIZE_WRONG:
		return http.StatusBadRequest
	}

	switch e {
	case ERROR_GUILD_NOT_FOUND,
		ERROR_BOSS_NOT_FOUND,
		ERROR_CATEGORY_NOT_FOUND,
		ERROR_RSN_NOT_FOUND,
		ERROR_TIME_NOT_FOUND,
		ERROR_RECORD_NOT_FOUND,
		ERROR_USER_NOT_FOUND,
		ERROR_WOMID_NOT_FOUND,
		ERROR_PARTICIPATION_NOT_FOUND,
		ERROR_GUILD_BOSS_NOT_FOUND,
		ERROR_GUILD_CATEGORY_NOT_FOUND,
		ERROR_TEAM_NOT_FOUND,
		ERROR_EVENT_NOT_FOUND,
		ERROR_ACHIEVEMENT_NOT_FOUND,
		ERROR_USER_ACHIEVEMENT_NOT_FOUND,
		ERROR_POINT_SOURCE_NOT_FOUND,
		ERROR_COMBAT_ACHIEVEMENT_NOT_FOUND,
		ERROR_GUILD_RANK_NOT_FOUND,
		ERROR_WOM_USER_NOT_FOUND,
		ERROR_WOM_COMPETITION_NOT_FOUND,
		ERROR_WOM_GROUP_NOT_FOUND,
		ERROR_REQUEST_NOT_FOUND:
		return http.StatusNotFound

	case ERROR_GUILD_EXISTS,
		ERROR_BOSS_EXISTS,
		ERROR_CATEGORY_EXISTS,
		ERROR_RSN_EXISTS,
		ERROR_TIME_EXISTS,
		ERROR_RECORD_EXISTS,
		ERROR_USER_EXISTS,
		ERROR_WOMID_EXISTS,
		ERROR_PARTICIPATION_EXISTS,
		ERROR_GUILD_BOSS_EXISTS,
		ERROR_GUILD_CATEGORY_EXISTS,
		ERROR_TEAM_EXISTS,
		ERROR_EVENT_EXISTS,
		ERROR_ACHIEVEMENT_EXISTS,
		ERROR_USER_ACHIEVEMENT_EXISTS,
		ERROR_POINT_SOURCE_EXISTS,
		ERROR_COMBAT_ACHIEVEMENT_EXISTS,
		ERROR_GUILD_RANK_EXISTS,
		ERROR_POINTS_ALREADY_GIVEN,
		ERROR_GUILD_WOM_GROUP_NOT_SET,
		ERROR_WOM_COMPETITION_NOT_FINISHED,
		ERROR_REQUEST_RESOLVED,
		ERROR_CA_ALREADY_DONE:
		return http.StatusConflict

	case ERROR_API_RATE_LIMITED,
		ERROR_WOM_RATE_LIMITED:
		return http.StatusTooManyRequests
	}

	return http.StatusInternalServerError
}
