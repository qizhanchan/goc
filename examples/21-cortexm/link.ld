/* Memory of QEMU's mps2-an385 board (Cortex-M3): 4 MiB of code memory at 0,
   4 MiB of RAM at 0x20000000. The rest is the runtime's cortex_m.ld. */
MEMORY
{
  FLASH (rx) : ORIGIN = 0x00000000, LENGTH = 4M
  RAM (rwx)  : ORIGIN = 0x20000000, LENGTH = 4M
}

INCLUDE cortex_m.ld
