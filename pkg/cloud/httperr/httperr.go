// Package httperr writes the errors a Cloud-aware route can return: the
// 24-hour window, a Graph API error, and an operation the channel lacks.
package httperr

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/felipeestevanatto/wamux/pkg/channel"
	cloud_service "github.com/felipeestevanatto/wamux/pkg/cloud"
)

// Write responds with err. It reports false, writing nothing, when err is none of
// those kinds, so the caller keeps its own fallback.
func Write(ctx *gin.Context, err error) bool {
	var windowErr *cloud_service.WindowExpiredError
	if errors.As(err, &windowErr) {
		ctx.JSON(http.StatusUnprocessableEntity, gin.H{
			"error": "cloud_window_expired", "message": windowErr.Error(),
			"details": gin.H{"contactId": windowErr.ContactID, "templateRequired": true,
				"expiresAt": windowErr.ExpiresAt},
		})
		return true
	}
	var apiErr *cloud_service.APIError
	if errors.As(err, &apiErr) {
		status := apiErr.Status
		if status == 0 {
			status = http.StatusInternalServerError
		}
		body := gin.H{"error": apiErr.Code, "message": apiErr.Message}
		if len(apiErr.Details) > 0 {
			body["details"] = apiErr.Details
		}
		if apiErr.RetryAfter > 0 {
			ctx.Header("Retry-After", strconv.Itoa(apiErr.RetryAfter))
		}
		ctx.JSON(status, body)
		return true
	}
	switch {
	case errors.Is(err, channel.ErrUnsupported):
		ctx.JSON(http.StatusUnprocessableEntity, gin.H{"error": "unsupported_on_channel", "message": err.Error()})
		return true
	case errors.Is(err, channel.ErrNotImplemented):
		ctx.JSON(http.StatusNotImplemented, gin.H{"error": "not_implemented_on_channel", "message": err.Error()})
		return true
	}
	return false
}
