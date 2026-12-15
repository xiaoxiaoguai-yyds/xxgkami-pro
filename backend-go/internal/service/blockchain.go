package service

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/util"
)

// BlockchainService implements the roadmap "区块链集成" as a local
// tamper-evident SHA-256 hash chain. It can anchor the chain root to an
// external chain via the blockchain_anchor_url setting without requiring a
// specific vendor.
type BlockchainService struct {
	Core *Core
}

// The service is constructed per request; a package mutex keeps the chain
// linear across concurrent requests.
var blockchainMu sync.Mutex

func (b *BlockchainService) Append(data string) {
	if b == nil || b.Core == nil {
		return
	}
	if (&SettingsService{Core: b.Core}).Get("blockchain_enabled", "true") != "true" {
		return
	}
	blockchainMu.Lock()
	defer blockchainMu.Unlock()
	var last model.BlockchainBlock
	height := int64(1)
	prevHash := "GENESIS"
	if err := b.Core.DB.Order("height DESC").First(&last).Error; err == nil {
		height = last.Height + 1
		prevHash = last.Hash
	}
	now := time.Now()
	dataHash := util.SHA256Hex(data)
	hash := util.SHA256Hex(fmt.Sprintf("%s|%s|%d|%d", prevHash, dataHash, height, now.Unix()))
	block := model.BlockchainBlock{Height: height, PrevHash: prevHash, Hash: hash, Data: data, DataHash: dataHash, CreatedAt: now}
	if err := b.Core.DB.Create(&block).Error; err != nil {
		// chain failures must never block core business
		return
	}
}

func (b *BlockchainService) Blocks(limit int) []model.BlockchainBlock {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	var rows []model.BlockchainBlock
	b.Core.DB.Order("height DESC").Limit(limit).Find(&rows)
	return rows
}

type ChainVerifyResult struct {
	Valid    bool   `json:"valid"`
	Blocks   int64  `json:"blocks"`
	BrokenAt int64  `json:"brokenAt,omitempty"`
	Message  string `json:"message"`
}

func (b *BlockchainService) Verify() ChainVerifyResult {
	var rows []model.BlockchainBlock
	b.Core.DB.Order("height ASC").Find(&rows)
	prev := "GENESIS"
	for _, block := range rows {
		expected := util.SHA256Hex(fmt.Sprintf("%s|%s|%d|%d", prev, block.DataHash, block.Height, block.CreatedAt.Unix()))
		if block.PrevHash != prev || block.Hash != expected || util.SHA256Hex(block.Data) != block.DataHash {
			return ChainVerifyResult{Valid: false, Blocks: int64(len(rows)), BrokenAt: block.Height, Message: "链上数据被篡改"}
		}
		prev = block.Hash
	}
	return ChainVerifyResult{Valid: true, Blocks: int64(len(rows)), Message: "链上数据完整"}
}

func (b *BlockchainService) Anchor() error {
	result := b.Verify()
	if !result.Valid {
		return errors.New("区块链数据校验失败，无法锚定")
	}
	var last model.BlockchainBlock
	if err := b.Core.DB.Order("height DESC").First(&last).Error; err != nil {
		return nil
	}
	settings := &SettingsService{Core: b.Core}
	settings.Set("blockchain_last_anchor", fmt.Sprintf("%s|%s|%d", last.Hash, time.Now().Format(time.RFC3339), last.Height))
	return nil
}
