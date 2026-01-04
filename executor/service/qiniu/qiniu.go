package qiniu

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/rs/zerolog/log"
	"gorm.io/gorm"
)

type QiniuService struct{}

// GetQiniuConfig returns the current Qiniu configuration
// Since we only store one configuration, we return the first one or create a default
func (s *QiniuService) GetQiniuConfig(c *gin.Context) {
	log.Debug().Msg("getting Qiniu configuration")

	var qiniuConfig model.QiniuConfig
	if err := global.DB.First(&qiniuConfig).Error; err != nil {
		// If no config exists, return default/empty config
		if errors.Is(err, gorm.ErrRecordNotFound) {
			log.Debug().Msg("no Qiniu configuration found, returning default")
			defaultConfig := &model.QiniuConfig{
				Zone:          "ZoneHuadong",
				Bucket:        "",
				ImgPath:       "",
				AccessKey:     "",
				SecretKey:     "",
				UseHTTPS:      false,
				UseCdnDomains: false,
				Folder:        "",
				ExpireDays:    0,
			}
			c.JSON(http.StatusOK, model.QiniuConfigResponse{
				Config: defaultConfig,
			})
			return
		}
		log.Error().Err(err).Msg("failed to get Qiniu configuration from database")
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	log.Debug().Msg("successfully retrieved Qiniu configuration")
	c.JSON(http.StatusOK, model.QiniuConfigResponse{
		Config: &qiniuConfig,
	})
}

// UpdateQiniuConfig updates the Qiniu configuration
// Since we only store one configuration, we update the first one or create a new one
func (s *QiniuService) UpdateQiniuConfig(c *gin.Context) {
	var req model.UpdateQiniuConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Debug().Err(err).Msg("invalid update Qiniu config request")
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	log.Debug().Msg("updating Qiniu configuration")

	var qiniuConfig model.QiniuConfig
	if err := global.DB.First(&qiniuConfig).Error; err != nil {
		// If no config exists, create a new one
		if errors.Is(err, gorm.ErrRecordNotFound) {
			log.Debug().Msg("no existing Qiniu configuration found, creating new one")
			qiniuConfig = model.QiniuConfig{
				Zone:          "ZoneHuadong",
				Bucket:        "",
				ImgPath:       "",
				AccessKey:     "",
				SecretKey:     "",
				UseHTTPS:      false,
				UseCdnDomains: false,
				Folder:        "",
				ExpireDays:    0,
			}
		} else {
			log.Error().Err(err).Msg("failed to query Qiniu configuration from database")
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}

	// Update all fields from request
	// Use pointers to distinguish between unset (nil) and set (including empty string)
	if req.Zone != nil {
		qiniuConfig.Zone = *req.Zone
	}
	if req.Bucket != nil {
		qiniuConfig.Bucket = *req.Bucket
	}
	if req.ImgPath != nil {
		qiniuConfig.ImgPath = *req.ImgPath // Can be empty string to clear
	}
	if req.AccessKey != nil {
		qiniuConfig.AccessKey = *req.AccessKey
	}
	if req.SecretKey != nil {
		qiniuConfig.SecretKey = *req.SecretKey
	}
	if req.Folder != nil {
		qiniuConfig.Folder = *req.Folder // Can be empty string to clear
	}
	if req.UseHTTPS != nil {
		qiniuConfig.UseHTTPS = *req.UseHTTPS
	}
	if req.UseCdnDomains != nil {
		qiniuConfig.UseCdnDomains = *req.UseCdnDomains
	}
	if req.ExpireDays != nil {
		qiniuConfig.ExpireDays = *req.ExpireDays
	}

	if err := global.DB.Save(&qiniuConfig).Error; err != nil {
		log.Error().Err(err).Msg("failed to save Qiniu configuration to database")
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	log.Info().Msg("Qiniu configuration updated successfully")
	c.JSON(http.StatusOK, model.QiniuConfigResponse{
		Config:  &qiniuConfig,
		Message: "Qiniu configuration updated successfully",
	})
}
