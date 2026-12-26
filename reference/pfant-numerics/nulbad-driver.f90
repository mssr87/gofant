! SPDX-License-Identifier: GPL-3.0-or-later
program generate_nulbad
  use iso_fortran_env, only: int64
  use pfantlib, only: ft2, rpi, lll, log_debug, log_info, log_and_halt, int2str, logging_console
  implicit none
  include 'revision.inc'
  include 'kernel_state.inc'

  real*8 :: x_fwhm, x_pat, cutoff
  real*8, allocatable :: fl(:), alfl(:)
  integer :: p_ift, ktot, j, jp1
  logical :: first

  if (storage_size(0.0) /= 32 .or. storage_size(0d0) /= 64) error stop 'unexpected real kinds'
  logging_console = .false.
  print '(a)', '{'
  print '(a)', '  "upstream_commit": "'//revision//'",'
  print '(a)', '  "resampling": ['
  first = .true.
  call sample_case('uneven_grid_and_exact_knots', [0d0, .4d0, 1.1d0, 2.9d0, 4d0], &
    [-0d0, 4d0, -6d0, 2d0, .5d0], [0d0, 0d0, .2d0, .4d0, .8d0, 1.2d0, 3.4d0, 4d0])
  call sample_case('wavelength_grid', [6550d0, 6550.02d0, 6550.04d0, 6550.06d0, 6550.08d0, 6550.1d0], &
    [1d0, .9d0, .6d0, .4d0, .75d0, .95d0], [6550d0, 6550.03d0, 6550.06d0, 6550.09d0])
  print '(a)', ''
  print '(a)', '  ],'
  print '(a)', '  "convolution": ['
  first = .true.
  call convolution_case('impulse', .3d0, .2d0, [0d0, 0d0, 0d0, 1d0, 0d0, 0d0, 0d0])
  call convolution_case('constant', .3d0, .1d0, [2d0, 2d0, 2d0, 2d0, 2d0, 2d0, 2d0, 2d0, 2d0, 2d0, 2d0])
  call convolution_case('asymmetric_signal', .3d0, .1d0, &
    [2d0, 1d0, -1d0, 4d0, -3d0, 5d0, 2d0, 6d0, 8d0, 2d0, 3d0, -2d0, 1d0])
  call convolution_case('one_tap', .01d0, .2d0, [2d0, 5d0])
  cutoff = 3d0 * (dble(sqrt(2.)) * (.3d0 / dble(2.35482)))
  call convolution_case('include_exact_cutoff', .3d0, cutoff, [1d0, 2d0, 5d0, 8d0])
  call convolution_case('exclude_outside_cutoff', .3d0, nearest(cutoff, 1d0), [1d0, 2d0, 5d0, 8d0])
  print '(a)', ''
  print '(a)', '  ]'
  print '(a)', '}'

contains
  include 'cafconvh.inc'
  include 'volut.inc'

  subroutine sample_case(name, x, y, targets)
    character(*), intent(in) :: name
    real*8, intent(in) :: x(:), y(:), targets(:)
    real*8 :: result(size(targets))

    call ft2(size(x), x, y, size(targets), targets, result)
    call emit(name, '"x":'//vector(x)//',"y":'//vector(y)//',"targets":'//vector(targets)//',"want":'//vector(result))
  end subroutine

  subroutine convolution_case(name, fwhm, step, samples)
    character(*), intent(in) :: name
    real*8, intent(in) :: fwhm, step, samples(:)

    x_fwhm = fwhm
    x_pat = step
    call cafconvh()
    j = (p_ift - 1) / 2
    jp1 = j + 1
    ktot = size(samples)
    if (ktot < p_ift) error stop 'signal is shorter than the kernel'
    fl = samples
    allocate(alfl(ktot))
    call volut()
    call emit(name, '"fwhm":'//bits(fwhm)//',"step":'//bits(step)//',"samples":'//vector(samples)// &
      ',"weights":'//vector(p_fi(:p_ift))//',"want":'//vector(alfl(jp1:ktot-j)))
    deallocate(alfl)
  end subroutine

  subroutine emit(name, fields)
    character(*), intent(in) :: name, fields
    if (.not. first) print '(a)', ','
    first = .false.
    write (*, '(a)', advance='no') '    {"name":"'//name//'",'//fields//'}'
  end subroutine

  function bits(value)
    real*8, intent(in) :: value
    character(18) :: bits
    write (bits, '(a,z16.16,a)') '"', transfer(value, 0_int64), '"'
  end function

  function vector(values)
    real*8, intent(in) :: values(:)
    character(:), allocatable :: vector
    integer :: i
    vector = '['
    do i = 1, size(values)
      if (i > 1) vector = vector//','
      vector = vector//bits(values(i))
    end do
    vector = vector//']'
  end function
end program
