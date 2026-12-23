param([Parameter(Mandatory)][string]$AdminAccount,[Parameter(Mandatory)][string]$AdminPassword)
$ErrorActionPreference='Stop';$base='http://127.0.0.1:13000/api'
$a=Invoke-RestMethod "$base/auth:signIn" -Method Post -ContentType application/json -Body (@{account=$AdminAccount;password=$AdminPassword}|ConvertTo-Json)
$h=@{Authorization=('Bearer '+$a.data.token)}
function Post($p,$b){Invoke-RestMethod "$base/$p" -Headers $h -Method Post -ContentType application/json -Body ($b|ConvertTo-Json -Depth 20)}
$existing=(Invoke-RestMethod "$base/collections/monthly_report/fields:list" -Headers $h).data.name
$fields=@(
 @{name='extraData';type='jsonb';defaultValue=@{}}
 @{name='formVersion';type='integer';defaultValue=1}
 @{name='status';type='string';interface='select';defaultValue='draft';uiSchema=@{title='状态';'x-component'='Select';enum=@(@{value='draft';label='草稿'},@{value='submitted';label='已提交'},@{value='returned';label='已退回'})}}
 @{name='version';type='integer';defaultValue=0;interface='integer';uiSchema=@{title='版本';'x-component'='InputNumber'}}
 @{name='submittedAt';type='date';interface='datetime';uiSchema=@{title='提交时间';'x-component'='DatePicker'}}
 @{name='returnReason';type='text';interface='textarea';uiSchema=@{title='退回原因';'x-component'='Input.TextArea'}}
 @{name='privateAttachment';type='belongsTo';target='report_files';foreignKey='privateAttachmentId';interface='m2o';uiSchema=@{title='私有附件';'x-component'='AssociationField'}}
)
foreach($f in $fields){if($f.name -notin $existing){$null=Post 'collections/monthly_report/fields:create' $f}}
foreach($role in @('reporter','manager')){
 $resources=(Invoke-RestMethod "$base/roles/$role/resources:list?appends[]=actions" -Headers $h).data
 $res=$resources|Where-Object name -eq monthly_report
 foreach($action in $res.actions){if($action.name -in @('view','export')){$action.fields=@($action.fields+@('status','version','submittedAt','returnReason','privateAttachment','privateAttachmentId','createdById','extraData','formVersion')|Select-Object -Unique)}}
 $null=Post "roles/$role/resources:update?filterByTk=$($res.id)" @{actions=$res.actions}
}
Write-Output 'Guard fields and read permissions ready.'

$uexisting=(Invoke-RestMethod "$base/collections/users/fields:list" -Headers $h).data.name
foreach($f in @(@{name='tbDisabled';type='boolean';defaultValue=$false},@{name='tbTokensValidAfter';type='bigInt'})){if($f.name -notin $uexisting){$null=Post 'collections/users/fields:create' $f}}
