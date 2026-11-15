package persistence

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/repository"
	"mayfly-go/pkg/contextx"
)

type planParameters = entity.PlanParametersRecord

type ParameterAuthorizer func(context.Context, string, string) error
type PlanParametersRepository struct {
	db        *gorm.DB
	codec     *ParameterAEAD
	authorize ParameterAuthorizer
}

func (r *PlanParametersRepository) SavePlanWithParameters(ctx context.Context, plan entity.OperationPlan, data []byte) (entity.OperationPlan, error) {
	if plan.GraphDigest != "" {
		return entity.OperationPlan{}, errors.New("graph must be saved atomically")
	}
	return r.savePlanWithParameters(ctx, plan, data)
}
func (r *PlanParametersRepository) savePlanWithParameters(ctx context.Context, plan entity.OperationPlan, data []byte) (entity.OperationPlan, error) {
	if r.authorize == nil || r.codec == nil || plan.PlanID == "" {
		return entity.OperationPlan{}, errors.New("parameter access unavailable")
	}
	if err := r.authorize(ctx, plan.PlanID, "write"); err != nil {
		return entity.OperationPlan{}, err
	}
	if plan.PlanHash != "" {
		return entity.OperationPlan{}, errors.New("prehashed plan cannot be rewritten")
	}
	plan = entity.NormalizeNewPlanExpiry(plan)
	canonical, digest, err := entity.CanonicalParameters(data)
	if err != nil {
		return entity.OperationPlan{}, err
	}
	plan.ParamDigest = digest
	plan.PlanHash, err = entity.ComputePlanHash(plan)
	if err != nil {
		return entity.OperationPlan{}, err
	}
	ciphertext, err := r.codec.Encrypt(string(canonical), plan.PlanID, plan.ParamRef, digest)
	if err != nil {
		return entity.OperationPlan{}, err
	}
	if ciphertext == "" {
		return entity.OperationPlan{}, errors.New("empty encrypted parameters")
	}
	plan.FillBaseInfo(contextx.GetLoginAccount(ctx))
	row := planParameters{PlanID: plan.PlanID, ParamRef: plan.ParamRef, ParamDigest: digest, Ciphertext: ciphertext}
	row.FillBaseInfo(contextx.GetLoginAccount(ctx))
	err = dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&plan).Error; err != nil {
			return err
		}
		return tx.Create(&row).Error
	})
	if err != nil {
		return entity.OperationPlan{}, err
	}
	return plan, nil
}

var _ repository.PlanParametersRepository = (*PlanParametersRepository)(nil)

func NewPlanParametersRepository(db *gorm.DB, codec *ParameterAEAD, authorize ParameterAuthorizer) *PlanParametersRepository {
	return &PlanParametersRepository{db: db, codec: codec, authorize: authorize}
}
func (r *PlanParametersRepository) Save(ctx context.Context, planID string, data []byte) error {
	if r.authorize == nil || r.codec == nil || planID == "" {
		return errors.New("parameter access unavailable")
	}
	if err := r.authorize(ctx, planID, "write"); err != nil {
		return err
	}
	var plan entity.OperationPlan
	if err := dbForContext(ctx, r.db).Where("plan_id = ?", planID).First(&plan).Error; err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(plan.ParamDigest)) != 1 {
		return errors.New("parameter digest mismatch")
	}
	ciphertext, err := r.codec.Encrypt(string(data), plan.PlanID, plan.ParamRef, plan.ParamDigest)
	if err != nil {
		return err
	}
	if ciphertext == "" {
		return errors.New("empty encrypted parameters")
	}
	row := planParameters{PlanID: planID, ParamRef: plan.ParamRef, ParamDigest: plan.ParamDigest, Ciphertext: ciphertext}
	row.FillBaseInfo(contextx.GetLoginAccount(ctx))
	return dbForContext(ctx, r.db).Create(&row).Error
}
func (r *PlanParametersRepository) Load(ctx context.Context, planID string) ([]byte, error) {
	if r.authorize == nil || r.codec == nil || planID == "" {
		return nil, errors.New("parameter access unavailable")
	}
	if err := r.authorize(ctx, planID, "read"); err != nil {
		return nil, err
	}
	var row planParameters
	if err := dbForContext(ctx, r.db).Where("plan_id = ?", planID).First(&row).Error; err != nil {
		return nil, err
	}
	var plan entity.OperationPlan
	if err := dbForContext(ctx, r.db).Where("plan_id = ?", planID).First(&plan).Error; err != nil {
		return nil, err
	}
	if row.ParamRef != plan.ParamRef || row.ParamDigest != plan.ParamDigest {
		return nil, errors.New("parameter reference mismatch")
	}
	plain, err := r.codec.Decrypt(row.Ciphertext, plan.PlanID, plan.ParamRef, plan.ParamDigest)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(plain))
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(plan.ParamDigest)) != 1 {
		return nil, errors.New("parameter digest mismatch")
	}
	return []byte(plain), nil
}
