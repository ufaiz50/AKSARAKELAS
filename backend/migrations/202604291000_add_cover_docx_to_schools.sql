-- Migration: add cover_docx and cover_docx_name columns to schools table
-- Created: 2026-04-29

ALTER TABLE schools ADD COLUMN IF NOT EXISTS cover_docx TEXT;
ALTER TABLE schools ADD COLUMN IF NOT EXISTS cover_docx_name VARCHAR(255);
