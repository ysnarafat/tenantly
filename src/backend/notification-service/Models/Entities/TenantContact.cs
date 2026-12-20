using System.ComponentModel.DataAnnotations;
using System.ComponentModel.DataAnnotations.Schema;

namespace TenantlyNotificationService.Models.Entities;

// Contact-only mapping for the proposed notification worker integration.
// National-ID fields are deliberately absent. Restrictive role grants are supplied
// in deploy/postgres/grants.sql and take effect only when that setup is integrated.
[Table("tenant_pii")]
public class TenantContact
{
    [Key]
    [Column("tenant_id")]
    public int TenantId { get; set; }

    [Column("phone_number")]
    [MaxLength(20)]
    public string? PhoneNumber { get; set; }

    [Column("email")]
    [MaxLength(100)]
    public string? Email { get; set; }
}
