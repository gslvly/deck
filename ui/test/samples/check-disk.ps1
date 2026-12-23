<#
检查磁盘剩余空间，不够就提醒
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string[]]$Computer,
    [int]$Limit = 10,
    [switch]$Quiet
)

$ErrorActionPreference = 'Stop'
$names = @{ C = '系统盘'; D = "数据盘" }

function Get-FreeSpace {
    param([string]$Name, [double]$Scale = 1GB)
    # 只看本地硬盘
    $disks = Get-CimInstance -ClassName Win32_LogicalDisk -ComputerName $Name | Where-Object { $_.DriveType -eq 3 }
    foreach ($disk in $disks) {
        [pscustomobject]@{
            Name = $disk.DeviceID
            Free = [math]::Round($disk.FreeSpace / $Scale, 2)
        }
    }
}

foreach ($item in $Computer) {
    try {
        $low = Get-FreeSpace -Name $item | Where-Object { $_.Free -lt $Limit }
        if ($low -and -not $Quiet) {
            Write-Warning "$item 只剩 $($low.Free) GB"
        } elseif ($null -eq $low) {
            Write-Output "$item 够用"
        }
    } catch {
        Write-Error $_.Exception.Message
        return $false
    }
}
