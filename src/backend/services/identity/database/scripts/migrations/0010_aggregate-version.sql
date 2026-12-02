-- LoginThrottle và RefreshToken thành aggregate (bug #456): cột version cho khoá lạc quan (repository Update chỉ ghi khi version khớp rồi tăng).
ALTER TABLE login_throttle ADD COLUMN version bigint NOT NULL DEFAULT 0;
ALTER TABLE refresh_token ADD COLUMN version bigint NOT NULL DEFAULT 0;
