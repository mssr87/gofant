program make_grid
  use iso_fortran_env, only: int32, int64, real32
  use file_models, only: moo_record, MOD_RECL, MOO_RECL, MOO_NTOT, MOO_NWAV, write_mod_record
  implicit none
  type(moo_record) :: model
  integer :: unit, record, layer, z, y, x, start
  real*8 :: offset, depth
  character(4096) :: input

  if (command_argument_count() == 1) then
    call get_command_argument(1, input)
    call extract_models(trim(input))
    stop
  end if

  open(newunit=unit, file='grid.mod', access='direct', status='replace', recl=MOD_RECL)
  record = 0
  do z = 0, 1
    do y = 0, 1
      do x = 0, 1
        record = record + 1
        model%asalog = z - 1
        model%teff = 4000 + 200*z + (1000 + 100*z)*y
        model%glog = 2d0 + 0.25d0*y + 0.5d0*z + 1.5d0*x
        model%asalalf = 0.01d0 * record
        model%nhe = 0.07d0 + 0.001d0*record
        write (model%tit, '(a,i0)') 'Synthetic model ', record
        model%tiabs = 'Synthetic grid'
        start = mod(record, 2)
        model%ntot = 3 + start
        do layer = 1, model%ntot
          offset = 0.03d0*record
          depth = (layer - start - 1)/10d0
          model%log_tau_ross(layer) = -2d0 + depth
          model%nh(layer) = 10d0**(10d0 + offset + depth)
          model%pe(layer) = 10d0**(-1d0 + 3*offset + depth)
          model%pg(layer) = 10d0**(2d0 + 2*offset + depth)
          model%teta(layer) = 1d0 + offset - depth
        end do
        call write_mod_record(unit, record, model)
      end do
    end do
  end do
  write (unit, rec=record+1) 9999
  close(unit)

contains
  subroutine extract_models(path)
    character(*), intent(in) :: path
    integer :: source, output
    integer(int64) :: size, record
    integer(int32) :: layers, wavelengths
    real(real32) :: reference_wavelength
    character(MOD_RECL-4) :: model_bytes

    open(newunit=source, file=path, access='stream', form='unformatted', status='old', action='read')
    inquire(unit=source, size=size)
    if (size <= 0 .or. mod(size, int(MOO_RECL, int64)) /= 0) error stop 'invalid .moo grid size'
    open(newunit=output, file='grid.mod', access='direct', status='new', recl=MOD_RECL)
    do record = 1, size/MOO_RECL
      read (source, pos=1+(record-1)*MOO_RECL) layers, model_bytes, reference_wavelength, wavelengths
      if (layers /= MOO_NTOT .or. wavelengths /= MOO_NWAV) error stop 'invalid .moo record header'
      write (output, rec=record) layers, model_bytes
    end do
    write (output, rec=record) 9999_int32
    close(output)
    close(source)
  end subroutine
end program
