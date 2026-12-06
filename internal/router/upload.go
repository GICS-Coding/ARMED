package router

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/internal/imageproc"
	"github.com/GICS-Coding/armed/internal/media"
	"github.com/GICS-Coding/armed/internal/model"
	"github.com/gin-gonic/gin"
)

const (
	maxImageBytes = 12 << 20
	maxTitleLen   = 255
	maxTextLen    = 5000
	maxShortLen   = 100
)

// UploadForm 是上传页的表单数据。
type UploadForm struct {
	Title           string
	Description     string
	Country         string
	ServiceBranch   string
	Era             string
	Scene           string
	TrustLevel      string
	SourceType      string
	SourceTitle     string
	SourceURL       string
	SourceStatement string
}

func uploadFormFrom(c *gin.Context) UploadForm {
	return UploadForm{
		Title:           strings.TrimSpace(c.PostForm("title")),
		Description:     strings.TrimSpace(c.PostForm("description")),
		Country:         strings.TrimSpace(c.PostForm("country")),
		ServiceBranch:   strings.TrimSpace(c.PostForm("service_branch")),
		Era:             strings.TrimSpace(c.PostForm("era")),
		Scene:           strings.TrimSpace(c.PostForm("scene")),
		TrustLevel:      strings.TrimSpace(c.PostForm("trust_level")),
		SourceType:      strings.TrimSpace(c.PostForm("source_type")),
		SourceTitle:     strings.TrimSpace(c.PostForm("source_title")),
		SourceURL:       strings.TrimSpace(c.PostForm("source_url")),
		SourceStatement: strings.TrimSpace(c.PostForm("source_statement")),
	}
}

func (f *UploadForm) normalize() error {
	f.TrustLevel = defaultString(f.TrustLevel, "unknown")
	f.SourceType = defaultString(f.SourceType, "original")
	if f.Title == "" {
		return errors.New("照片标题不能为空")
	}
	if len([]rune(f.Title)) > maxTitleLen {
		return fmt.Errorf("照片标题不能超过 %d 个字符", maxTitleLen)
	}
	if len([]rune(f.Description)) > maxTextLen {
		return fmt.Errorf("描述不能超过 %d 个字符", maxTextLen)
	}
	for name, value := range map[string]string{
		"国别": f.Country, "军种": f.ServiceBranch, "年代": f.Era,
		"场景": f.Scene, "来源标题": f.SourceTitle,
	} {
		if len([]rune(value)) > maxShortLen {
			return fmt.Errorf("%s不能超过 %d 个字符", name, maxShortLen)
		}
	}
	if len([]rune(f.SourceStatement)) > maxTextLen {
		return fmt.Errorf("来源声明不能超过 %d 个字符", maxTextLen)
	}
	if !validTrustLevel[f.TrustLevel] {
		return errors.New("信任等级无效")
	}
	if !validSourceType[f.SourceType] {
		return errors.New("来源类型无效")
	}
	if f.SourceTitle == "" {
		return errors.New("来源卡标题不能为空")
	}
	if f.SourceURL != "" {
		u, err := url.Parse(f.SourceURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("来源链接必须是 http/https 地址")
		}
	}
	return nil
}

var validTrustLevel = map[string]bool{
	"official": true, "verified": true, "community": true, "unknown": true,
}

var validSourceType = map[string]bool{
	"original": true, "public_repost": true, "collection": true, "replica": true,
}

func defaultString(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func readImage(c *gin.Context) ([]byte, error) {
	header, err := c.FormFile("image")
	if err != nil {
		return nil, errors.New("请选择要上传的图片")
	}
	if header.Size > maxImageBytes {
		return nil, fmt.Errorf("图片不能超过 %d MiB", maxImageBytes>>20)
	}
	f, err := header.Open()
	if err != nil {
		return nil, errors.New("读取上传图片失败")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImageBytes+1))
	if err != nil {
		return nil, errors.New("读取上传图片失败")
	}
	if len(data) > maxImageBytes {
		return nil, fmt.Errorf("图片不能超过 %d MiB", maxImageBytes>>20)
	}
	return data, nil
}

func (a *App) uploadSubmit(c *gin.Context) {
	if err := c.Request.ParseMultipartForm(maxImageBytes); err != nil {
		a.renderUploadError(c, http.StatusBadRequest, "上传内容过大或格式错误", uploadFormFrom(c))
		return
	}
	form := uploadFormFrom(c)
	if err := form.normalize(); err != nil {
		a.renderUploadError(c, http.StatusBadRequest, err.Error(), form)
		return
	}
	data, err := readImage(c)
	if err != nil {
		a.renderUploadError(c, http.StatusBadRequest, err.Error(), form)
		return
	}
	if a.DB == nil || a.Media == nil {
		a.renderUploadError(c, http.StatusServiceUnavailable, "上传服务暂不可用", form)
		return
	}
	claims := auth.ClaimsFrom(c)
	if claims == nil {
		c.Redirect(http.StatusFound, "/login?next=%2Fupload")
		return
	}
	userID, err := claims.UserID()
	if err != nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}

	out, err := imageproc.Process(data)
	if err != nil {
		a.renderUploadError(c, http.StatusBadRequest, err.Error(), form)
		return
	}

	ctx := c.Request.Context()
	tx := a.DB.WithContext(ctx).Begin()
	source := model.Source{
		SourceType: form.SourceType,
		Title:      form.SourceTitle,
		URL:        form.SourceURL,
		Statement:  form.SourceStatement,
		CreatedBy:  &userID,
	}
	if err := tx.Create(&source).Error; err != nil {
		tx.Rollback()
		a.renderUploadError(c, http.StatusInternalServerError, "保存来源卡失败", form)
		return
	}
	photo := model.Photo{
		Title:          form.Title,
		Description:    form.Description,
		SourceID:       source.ID,
		UploaderID:     &userID,
		Country:        form.Country,
		ServiceBranch:  form.ServiceBranch,
		Era:            form.Era,
		Scene:          form.Scene,
		TrustLevel:     form.TrustLevel,
		ReviewStatus:   "pending",
		EXIFStripped:   true,
		Boxes:          json.RawMessage("[]"),
		Metadata:       json.RawMessage("{}"),
		OriginalWidth:  out.Width,
		OriginalHeight: out.Height,
	}
	if err := tx.Omit("Boxes", "Metadata").Create(&photo).Error; err != nil {
		tx.Rollback()
		a.renderUploadError(c, http.StatusInternalServerError, "保存照片信息失败", form)
		return
	}

	originalPath, err := a.Media.Save(ctx, media.KindOriginal, photo.ID, out.Ext, bytes.NewReader(out.Original))
	if err != nil {
		tx.Rollback()
		a.Log.Error("保存原图失败", "err", err)
		a.renderUploadError(c, http.StatusInternalServerError, "保存图片失败", form)
		return
	}
	thumbPath, err := a.Media.Save(ctx, media.KindThumb, photo.ID, ".jpg", bytes.NewReader(out.Thumb))
	if err != nil {
		tx.Rollback()
		a.Log.Error("保存缩略图失败", "err", err)
		a.renderUploadError(c, http.StatusInternalServerError, "保存图片失败", form)
		return
	}
	mediumPath, err := a.Media.Save(ctx, media.KindMedium, photo.ID, ".jpg", bytes.NewReader(out.Medium))
	if err != nil {
		tx.Rollback()
		a.Log.Error("保存中图失败", "err", err)
		a.renderUploadError(c, http.StatusInternalServerError, "保存图片失败", form)
		return
	}

	if err := tx.Model(&photo).Updates(map[string]any{
		"original_path": originalPath,
		"thumb_path":    thumbPath,
		"medium_path":   mediumPath,
	}).Error; err != nil {
		tx.Rollback()
		a.Log.Error("更新照片路径失败", "err", err)
		a.renderUploadError(c, http.StatusInternalServerError, "保存图片失败", form)
		return
	}
	if err := tx.Commit().Error; err != nil {
		a.Log.Error("提交上传事务失败", "err", err)
		a.renderUploadError(c, http.StatusInternalServerError, "保存图片失败", form)
		return
	}
	c.Redirect(http.StatusFound, fmt.Sprintf("/edit/%d?uploaded=1", photo.ID))
}

func (a *App) renderUploadError(c *gin.Context, status int, message string, form UploadForm) {
	data := a.pageData(c, "上传", "upload")
	data.Error = message
	data.Data = map[string]any{"Form": form}
	a.Renderer.Render(c, "upload", status, data)
}
