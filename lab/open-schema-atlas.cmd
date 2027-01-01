@echo off
uv run --offline --with playwright python "%~dp0windows.py" %*
exit /b %errorlevel%
