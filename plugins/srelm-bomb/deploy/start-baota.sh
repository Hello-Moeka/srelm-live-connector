#!/usr/bin/env bash
# 宝塔面板「网站 -> Go项目」启动包装脚本
# 项目目录：/www/wwwroot/bomb.app.srelm.cn
set -euo pipefail

APP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENV_FILE="${BOMB_ENV_FILE:-${APP_DIR}/.env}"

if [[ -f "${ENV_FILE}" ]]; then
  set -a
  # shellcheck disable=SC1090
  source "${ENV_FILE}"
  set +a
fi

export BOMB_LISTEN_ADDR="${BOMB_LISTEN_ADDR:-127.0.0.1:18082}"
export BOMB_MAX_ROOMS="${BOMB_MAX_ROOMS:-200}"
export BOMB_IDLE_TTL="${BOMB_IDLE_TTL:-30m}"

BIN_PATH="${APP_DIR}/srelm-bomb-server"
exec "${BIN_PATH}" --addr "${BOMB_LISTEN_ADDR}" --max-rooms "${BOMB_MAX_ROOMS}" --idle-ttl "${BOMB_IDLE_TTL}"
