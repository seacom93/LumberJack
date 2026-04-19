-- Run this against your SQL Server database to produce metadata JSON.
-- Usage: sqlcmd -S server -d YourDB -i dump_metadata.sql -o metadata.json -y 0 -h -1
-- Then remove the first/last lines if needed to get clean JSON.

SET NOCOUNT ON;

DECLARE @json NVARCHAR(MAX) = '{';

-- Columns
SET @json = @json + '"columns":' + (
    SELECT
        c.object_id,
        OBJECT_NAME(c.object_id) AS table_name,
        CASE WHEN o.type = 'U' THEN 'USER_TABLE' ELSE o.type_desc END AS object_type,
        c.column_id,
        c.name AS column_name,
        TYPE_NAME(c.system_type_id) AS data_type,
        c.max_length,
        c.precision,
        c.scale,
        c.is_nullable,
        c.is_identity
    FROM sys.columns c
    JOIN sys.objects o ON c.object_id = o.object_id
    WHERE o.type IN ('U')
    ORDER BY c.object_id, c.column_id
    FOR JSON PATH
) + ',';

-- Allocation units
SET @json = @json + '"allocation_units":' + (
    SELECT
        au.allocation_unit_id,
        au.type_desc AS alloc_type,
        OBJECT_NAME(p.object_id) AS table_name,
        p.object_id,
        p.index_id,
        i.name AS index_name,
        CASE
            WHEN i.type = 0 THEN 'HEAP'
            WHEN i.type = 1 THEN 'CLUSTERED'
            WHEN i.type = 2 THEN 'NONCLUSTERED'
            ELSE i.type_desc
        END AS index_type
    FROM sys.allocation_units au
    JOIN sys.partitions p ON au.container_id = p.hobt_id
    JOIN sys.objects o ON p.object_id = o.object_id
    LEFT JOIN sys.indexes i ON p.object_id = i.object_id AND p.index_id = i.index_id
    WHERE o.type = 'U'
    ORDER BY p.object_id, p.index_id
    FOR JSON PATH
) + ',';

-- Index columns
SET @json = @json + '"index_columns":' + (
    SELECT
        OBJECT_NAME(ic.object_id) AS table_name,
        i.name AS index_name,
        ic.index_id,
        ic.column_id,
        c.name AS column_name,
        ic.key_ordinal,
        ic.is_included_column
    FROM sys.index_columns ic
    JOIN sys.indexes i ON ic.object_id = i.object_id AND ic.index_id = i.index_id
    JOIN sys.columns c ON ic.object_id = c.object_id AND ic.column_id = c.column_id
    JOIN sys.objects o ON ic.object_id = o.object_id
    WHERE o.type = 'U'
    ORDER BY ic.object_id, ic.index_id, ic.key_ordinal
    FOR JSON PATH
);

SET @json = @json + '}';

PRINT @json;
