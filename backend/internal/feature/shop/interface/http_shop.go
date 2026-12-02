package interfaces

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"pinshaoshao/internal/feature/shop/domain"

	"pinshaoshao/internal/feature/shop/application"
	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

// ShopService is the shop service surface the controller depends on.
type ShopService interface {
	Login(ctx context.Context, input application.LoginInput) (string, error)
	Register(ctx context.Context, input application.RegisterShopInput) (string, error)
	Logout(ctx context.Context, token string) error
	GetProfile(ctx context.Context, shopID int) (*domain.Shop, error)
	UpdateProfile(ctx context.Context, shopID int, input application.UpdateShopProfileInput) (*domain.Shop, error)
}

type ShopController struct {
	shopService ShopService
}

func NewShopController(shopService ShopService) *ShopController {
	return &ShopController{shopService: shopService}
}

// Login authenticates a shop and returns a session token.
//
// @Summary     Merchant login
// @Description Verify the shop username and password, and return a session token on success.
// @Tags        Merchant Authentication
// @Accept      json
// @Produce     json
// @Param       request body httpx.LoginRequest true "Login credentials"
// @Success     200 {object} httpx.TokenResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Router      /merchant/login [post]
func (c *ShopController) Login(ctx *gin.Context) {
	httpx.Login(ctx, func(ctx context.Context, username, password string) (string, error) {
		return c.shopService.Login(ctx, application.LoginInput{
			Username: username,
			Password: password,
		})
	}, domain.ErrInvalidCredentials, domain.ErrShopBanned)
}

// Register creates a shop and returns a session token.
//
// @Summary     Merchant registration
// @Description Create a shop account and return a session token on success.
// @Tags        Merchant Authentication
// @Accept      json
// @Produce     json
// @Param       request body ShopRegisterRequest true "Registration details"
// @Success     201 {object} httpx.TokenResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     409 {object} httpx.ErrorResponse "Username or email already exists"
// @Failure     500 {object} httpx.ErrorResponse
// @Router      /merchant/register [post]
func (c *ShopController) Register(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Pragma", "no-cache")

	var req ShopRegisterRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: httpx.InvalidJSONMessage,
		})
		return
	}

	token, err := c.shopService.Register(ctx.Request.Context(), application.RegisterShopInput{
		Username: req.Username,
		Name:     req.Name,
		Password: req.Password,
		Email:    req.Email,
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidShopName):
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidShopName.Error()})
		case errors.Is(err, domain.ErrShopUsernameTaken),
			errors.Is(err, domain.ErrShopEmailTaken):
			ctx.JSON(http.StatusConflict, httpx.ErrorResponse{
				Error: domain.ErrShopRegistrationConflict.Error(),
			})
		default:
			slog.ErrorContext(ctx.Request.Context(), "register shop", "error", err)
			ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
				Error: httpx.InternalServerMessage,
			})
		}
		return
	}
	ctx.JSON(http.StatusCreated, httpx.TokenResponse{
		Token: token,
	})
}

// Logout revokes the current shop session.
//
// @Summary     Merchant logout
// @Description Revoke the current shop session token.
// @Tags        Merchant Authentication
// @Security    BearerAuth
// @Success     204
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Router      /merchant/logout [post]
func (c *ShopController) Logout(ctx *gin.Context) {
	token := authctx.MustToken(ctx, authctx.ShopTokenKey, "controller.ShopController.Logout: route is not protected by ShopAuth")
	httpx.Logout(ctx, token, c.shopService.Logout)
}

// GetProfile returns the profile of the authenticated shop.
//
// @Summary     Get merchant shop profile
// @Description Return the profile of the authenticated shop.
// @Tags        Merchant Shop
// @Produce     json
// @Success     200 {object} ShopProfileResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/shop [get]
func (c *ShopController) GetProfile(ctx *gin.Context) {
	shop, err := c.shopService.GetProfile(ctx.Request.Context(), authctx.MustShopID(ctx))
	if err != nil {
		if errors.Is(err, domain.ErrShopNotFound) {
			ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{
				Error: domain.ErrShopNotFound.Error(),
			})
			return
		}
		slog.ErrorContext(ctx.Request.Context(), "get shop profile", "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
			Error: httpx.InternalServerMessage,
		})
		return
	}

	ctx.JSON(http.StatusOK, newShopProfileResponse(shop))
}

// UpdateProfile updates the editable profile fields of the authenticated shop.
//
// @Summary     Update merchant shop profile
// @Description Update the display name and description of the authenticated shop.
// @Tags        Merchant Shop
// @Accept      json
// @Produce     json
// @Param       request body UpdateShopProfileRequest true "Profile fields"
// @Success     200 {object} ShopProfileResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/shop [patch]
func (c *ShopController) UpdateProfile(ctx *gin.Context) {
	var req UpdateShopProfileRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: httpx.InvalidJSONMessage,
		})
		return
	}

	description := ""
	if req.Description != nil {
		description = *req.Description
	}

	shop, err := c.shopService.UpdateProfile(
		ctx.Request.Context(),
		authctx.MustShopID(ctx),
		application.UpdateShopProfileInput{
			Name:        req.Name,
			Description: description,
		},
	)
	if err != nil {
		if errors.Is(err, domain.ErrShopNotFound) {
			ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{
				Error: domain.ErrShopNotFound.Error(),
			})
			return
		}
		if errors.Is(err, domain.ErrInvalidShopName) {
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidShopName.Error()})
			return
		}
		slog.ErrorContext(ctx.Request.Context(), "update shop profile", "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
			Error: httpx.InternalServerMessage,
		})
		return
	}

	ctx.JSON(http.StatusOK, newShopProfileResponse(shop))
}

func newShopProfileResponse(shop *domain.Shop) ShopProfileResponse {
	return ShopProfileResponse{
		ID:          shop.ID,
		Username:    shop.Username,
		Name:        shop.Name,
		Description: shop.Description,
		Email:       shop.Email,
		Status:      string(shop.Status),
		CreatedAt:   shop.CreatedAt,
		UpdatedAt:   shop.UpdatedAt,
	}
}
