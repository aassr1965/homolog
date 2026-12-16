<#
.SYNOPSIS
    Hook pre-commit SANAD PHARMA (rapide, cible sur les fichiers stages).
    Active automatiquement via : git config core.hooksPath .githooks
    Pour ignorer exceptionnellement : git commit --no-verify
#>

$ErrorActionPreference = "Stop"

function Write-Info($msg) { Write-Host "==> [pre-commit] $msg" -ForegroundColor Cyan }
function Write-Ok($msg)   { Write-Host "    [OK] $msg" -ForegroundColor Green }
function Write-Fail($msg) { Write-Host "`n[ERREUR pre-commit] $msg" -ForegroundColor Red }

$staged = @(git --no-optional-locks diff --cached --name-only --diff-filter=ACMR)
if ($staged.Count -eq 0) {
    exit 0
}

# 1. Auto-regeneration de la base fonctionnelle Sanad Assistant si ses sources changent
$kbTriggers = @(
    $staged | Where-Object {
        $_ -eq "web/index.html" -or
        $_ -eq "docs/validation/PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md" -or
        $_ -like "internal/domain/*.go" -or
        $_ -like "internal/assistant/kbgen/*" -or
        $_ -like "cmd/gen-assistant-kb/*"
    }
)
if ($kbTriggers.Count -gt 0) {
    Write-Info "Sources Sanad Assistant modifiees ($($kbTriggers.Count)) : regeneration de la base (go generate)..."
    go generate ./internal/assistant/...
    if ($LASTEXITCODE -ne 0) {
        Write-Fail "go generate ./internal/assistant/... a echoue (verifier le garde-fou anti-fuite)."
        exit 1
    }
    git add internal/assistant/generated/app_knowledge.json
    if ($LASTEXITCODE -ne 0) { exit 1 }

    Write-Info "Verification anti-fuite et fraicheur (go test ./internal/assistant/kbgen/...)..."
    go test ./internal/assistant/kbgen/...
    if ($LASTEXITCODE -ne 0) {
        Write-Fail "Les tests kbgen ont echoue."
        exit 1
    }
    Write-Ok "Base Sanad Assistant a jour et stagee."
}

# 2. Controle gofmt + go vet sur les fichiers Go stages
$goFiles = @($staged | Where-Object { $_ -like "*.go" -and (Test-Path $_) })
if ($goFiles.Count -gt 0) {
    Write-Info "Controle du formatage gofmt sur $($goFiles.Count) fichier(s) Go stage(s)..."
    $unformatted = @(& gofmt -l @goFiles)
    if ($unformatted.Count -gt 0) {
        Write-Fail "Les fichiers Go suivants ne sont pas formates :"
        $unformatted | ForEach-Object { Write-Host "  - $_" -ForegroundColor Yellow }
        Write-Host "Executez : gofmt -w $($unformatted -join ' ')" -ForegroundColor Yellow
        exit 1
    }
    Write-Ok "Formatage Go valide."

    Write-Info "Analyse statique Go (go vet ./...)..."
    go vet ./...
    if ($LASTEXITCODE -ne 0) {
        Write-Fail "go vet a detecte des anomalies."
        exit 1
    }
    Write-Ok "go vet valide."
}

# 3. Verification syntaxique JS (node --check) sur les fichiers JS stages
$jsFiles = @($staged | Where-Object { ($_ -like "web/js/*.js" -or $_ -like "web/portal/*.js") -and (Test-Path $_) })
if ($jsFiles.Count -gt 0) {
    $nodeCmd = Get-Command node -ErrorAction SilentlyContinue
    if ($nodeCmd) {
        Write-Info "Verification syntaxique JS sur $($jsFiles.Count) fichier(s)..."
        foreach ($f in $jsFiles) {
            & node --check $f
            if ($LASTEXITCODE -ne 0) {
                Write-Fail "Erreur syntaxique JS dans $f"
                exit 1
            }
        }
        Write-Ok "Syntaxe JS validee."
    } else {
        Write-Warning "node introuvable : verification syntaxique JS ignoree."
    }
}

# 4. Garde-fou AGENTS.md §4 : interdiction des boites natives (alert / confirm / prompt) dans les lignes ajoutees
$webFiles = @($staged | Where-Object { ($_ -like "web/js/*.js" -or $_ -like "web/portal/*.js" -or $_ -like "web/*.html") -and (Test-Path $_) })
if ($webFiles.Count -gt 0) {
    Write-Info "Controle AGENTS.md (zero alert/confirm/prompt natif)..."
    $violations = @()
    foreach ($f in $webFiles) {
        $addedLines = @(git --no-optional-locks diff --cached -U0 -- $f | Where-Object { $_ -match '^\+[^+]' })
        foreach ($line in $addedLines) {
            $code = $line.Substring(1)
            # Ignorer les commentaires simples
            if ($code.TrimStart().StartsWith("//") -or $code.TrimStart().StartsWith("*")) { continue }
            if ($code -match '\b(window\.)?(alert|confirm|prompt)\s*\(') {
                $violations += "${f}: $($code.Trim())"
            }
        }
    }
    if ($violations.Count -gt 0) {
        Write-Fail "Boite native interdite detectee (AGENTS.md §4 — utilisez showToast / showConfirmModal / showPromptModal / showNotifyModal) :"
        $violations | ForEach-Object { Write-Host "  - $_" -ForegroundColor Yellow }
        exit 1
    }
    Write-Ok "Aucune boite native ajoutee."
}

Write-Host "[pre-commit] Tous les controles ont reussi." -ForegroundColor Green
exit 0
