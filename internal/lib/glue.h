/* cgo glue: one heap-allocated block per device holding the C device, its
 * port struct and the Go handle (cgo.Handle) used by the callbacks.
 * (malloc is used here, in the PC binding only - never in f5288_lib.) */
#ifndef F5288_GLUE_H
#define F5288_GLUE_H

#include <stdint.h>
#include "f5288.h"
#include "f5288_beam.h"

typedef struct {
    f5288_dev_t dev;
    f5288_port_t port;
    uintptr_t handle;
} gb_dev_t;

gb_dev_t *gb_new(uintptr_t handle, uint8_t chip, int *rc);
void gb_free(gb_dev_t *g);
void gb_set_confirm(gb_dev_t *g, int on);

#endif
