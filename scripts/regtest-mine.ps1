param(
  [int]$Blocks = 1,
  [string]$Address = ""
)

$body = @{ blocks = $Blocks }
if ($Address -ne "") {
  $body.address = $Address
}
$json = $body | ConvertTo-Json
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/regtest/mine" -Method POST -ContentType "application/json" -Body $json | ConvertTo-Json -Depth 4
