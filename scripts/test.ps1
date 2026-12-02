# Run every test natively on Windows: Go (unit and integration), the engine, web and the workers.
# It is the test half of scripts\ci.ps1, so the two cannot disagree.
# Usage: scripts\test.ps1 [-All] [-Serial] [-Only go|engine|web]
& "$PSScriptRoot\ci.ps1" -TestsOnly @args
exit $LASTEXITCODE
