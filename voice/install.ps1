# Fetches the voice model into this folder (about 3.5 GB) and makes the fixed lines.
# Needs uv: https://docs.astral.sh/uv/
# Nothing is installed outside the project folder, and it runs on the processor only.
#   Model:   huggingface.co/ResembleAI/chatterbox-turbo (3.0 GB), pinned revision
#   Program: github.com/resemble-ai/chatterbox, pinned revision
#   Python packages: pypi.org and download.pytorch.org (0.45 GB), pinned versions
$ErrorActionPreference = 'Stop'
$here = $PSScriptRoot
$env:UV_PYTHON_INSTALL_DIR = "$here\python"
$env:UV_CACHE_DIR = "$here\cache"
$env:UV_LINK_MODE = 'copy'
$env:UV_PYTHON_INSTALL_BIN = "0"  # do not add python to the user folder
$env:UV_PYTHON_INSTALL_REGISTRY = "0"
$python = "$here\env\Scripts\python.exe"
function Test-Step($what) { if ($LASTEXITCODE -ne 0) { throw "$what failed" } }

if (-not (Test-Path $python)) {
  uv venv --managed-python --python 3.11 "$here\env"; Test-Step 'Making the Python environment'
}
uv pip install --python $python --only-binary :all: --index https://download.pytorch.org/whl/cpu --index-strategy unsafe-best-match -r "$here\requirements.txt"
Test-Step 'Installing the packages'
uv pip install --python $python --no-deps 'https://github.com/resemble-ai/chatterbox/archive/5de7a54aa4e5e2baadb0182dde554908b48b85c2.zip'
Test-Step 'Installing Chatterbox'

$model = "$here\model"
[void](New-Item -ItemType Directory -Force $model)
$from = 'https://huggingface.co/ResembleAI/chatterbox-turbo/resolve/749d1c1a46eb10492095d68fbcf55691ccf137cd'
# name = size in bytes, SHA-256 (empty for the small text files)
$files = [ordered]@{
  't3_turbo_v1.safetensors' = @(1915480052, 'fcf1f8c1d651bb7e3acd69ee5be269b4ac10c02980b7708213d598bc9f7cdf87')
  's3gen_meanflow.safetensors' = @(1064875036, 'd65cb687a2ed581ee6cc297e919ffefa63386944f42364ae13b78a594945514f')
  've.safetensors' = @(5695784, 'f0921cab452fa278bc25cd23ffd59d36f816d7dc5181dd1bef9751a7fb61f63c')
  'conds.pt' = @(169454, 'b1852099306fd6a7814eb9d0bd10186caba7249596cc23868f78a0eefbfa5033')
  'tokenizer_config.json' = @(3878, '')
  'special_tokens_map.json' = @(470, '')
  'added_tokens.json' = @(418, '')
  'vocab.json' = @(999186, '')
  'merges.txt' = @(456318, '')
}
foreach ($name in $files.Keys) {
  $size, $hash = $files[$name]
  $file = "$model\$name"
  if (-not (Test-Path $file) -or (Get-Item $file).Length -ne $size) {
    curl.exe -fL --retry 5 -C - -o $file "$from/$name"; Test-Step "Downloading $name"
  }
  if ((Get-Item $file).Length -ne $size) { throw "$name has the wrong size" }
  if ($hash -and (Get-FileHash $file -Algorithm SHA256).Hash -ne $hash) { throw "$name is damaged" }
}

& $python "$here\speak.py" --new; Test-Step 'Making the lines'
Set-Content "$model\READY" 'complete'  # from now on the app uses this voice
Remove-Item -Recurse -Force "$here\cache" -ErrorAction SilentlyContinue  # only needed while installing
