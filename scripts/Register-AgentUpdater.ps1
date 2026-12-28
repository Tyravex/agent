# Register only after the standalone worker has passed local health checks.
[CmdletBinding(SupportsShouldProcess=$true)]
param(
 [Parameter(Mandatory=$true)][string]$WorkerPath,
 [Parameter(Mandatory=$true)][string]$ConfigPath,
 [Parameter(Mandatory=$true)][string]$InitialDirectory,
 [Parameter(Mandatory=$true)][string]$StateDirectory,
 [Parameter(Mandatory=$true)][string]$PublicKeyPath
)
$ErrorActionPreference='Stop'
foreach($value in @($WorkerPath,$ConfigPath,$InitialDirectory,$StateDirectory,$PublicKeyPath)) {
 if(-not [IO.Path]::IsPathRooted($value) -or $value.Contains('"') -or $value.Contains("`n") -or $value.Contains("`r")){throw 'Only absolute paths without quotes or newlines are accepted.'}
}
foreach($value in @($WorkerPath,$ConfigPath,$InitialDirectory,$PublicKeyPath)) {if(-not(Test-Path -LiteralPath $value)){throw "Required local path is missing: $value"}}
$arguments='-config "'+$ConfigPath+'" -initial "'+$InitialDirectory+'" -state "'+$StateDirectory+'" -public-key "'+$PublicKeyPath+'"'
if($PSCmdlet.ShouldProcess('Tyravex Agent Updater','Register a startup task under SYSTEM; the existing Agent task must be stopped first')){
 $action=New-ScheduledTaskAction -Execute $WorkerPath -Argument $arguments -WorkingDirectory (Split-Path -LiteralPath $ConfigPath)
 $trigger=New-ScheduledTaskTrigger -AtStartup
 $principal=New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
 $settings=New-ScheduledTaskSettingsSet -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1) -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew -StartWhenAvailable
 Register-ScheduledTask -TaskName 'Tyravex Agent Updater' -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null
 Write-Host 'Task registered. Start it explicitly after stopping the previous Agent launcher.'
}
