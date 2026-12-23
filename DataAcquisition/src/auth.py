import hashlib
import hmac
import logging

from fastapi import Security, status
from fastapi.exceptions import HTTPException
from fastapi.security.api_key import APIKeyHeader
from starlette.requests import Request

from src.config import ACCESS_KEY_HASH

logger = logging.getLogger(__name__)

API_KEY_NAME = "X-ACCESS-KEY"
api_key_header = APIKeyHeader(name=API_KEY_NAME, auto_error=False)


def verify_api_key(request: Request = None, provided_key: str = Security(api_key_header)):
    client_ip = request.client.host if request else "unknown"
    if not provided_key:
        logger.warning("Missing API key from %s", client_ip)
        raise HTTPException(status_code=status.HTTP_403_FORBIDDEN, detail="Missing API key")

    provided_hash = hashlib.sha256(provided_key.encode()).hexdigest()

    if hmac.compare_digest(provided_hash, ACCESS_KEY_HASH):
        return provided_key

    logger.warning("Invalid API key from %s", client_ip)
    raise HTTPException(status_code=status.HTTP_403_FORBIDDEN, detail="Invalid API key")
