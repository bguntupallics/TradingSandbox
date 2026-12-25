import hashlib
import os
import sys
from pathlib import Path

# Path(__file__).parents[1] == the directory one level up from tests/ (i.e. project root)
project_root = Path(__file__).parents[1].resolve()
sys.path.insert(0, str(project_root))

# ─── Test credentials ─────────────────────────────────────────────────────────
# Set BEFORE any src.* imports so config.py sees them at module load time.
TEST_ACCESS_KEY = "test-key-for-unit-tests"
TEST_ACCESS_KEY_HASH = hashlib.sha256(TEST_ACCESS_KEY.encode()).hexdigest()

os.environ["ALPACA_API_KEY"] = "PK_TEST_FAKE_KEY"
os.environ["ALPACA_API_SECRET"] = "FAKE_SECRET"
os.environ["ACCESS_KEY_HASH"] = TEST_ACCESS_KEY_HASH

import pytest  # noqa: E402 — must come after env setup above


@pytest.fixture(autouse=True)
def _clear_caches():
    """Clear all TTL and asset caches before each test so cached results
    from one test never leak into the next."""
    import src.services as svc

    svc.latest_trade_cache.clear()
    svc.market_status_cache.clear()
    svc.company_info_cache.clear()
    svc.calendar_cache.clear()
    svc.full_history_cache.clear()
    svc._cached_assets = []
    svc._asset_cache_time = 0
