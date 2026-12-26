! SPDX-License-Identifier: GPL-3.0-or-later
program generate_synthesis
  use iso_fortran_env, only: int64
  use dimensions, only: MAX_MODELES_NTOT
  use misc_math, only: ftlin3, hjenor
  use flin, only: flin1, flinh
  implicit none
  include 'revision.inc'

  integer :: jjmax, m_dtot, m_dhmi, m_dhpi
  real*8, allocatable :: allh(:), tauhn(:), m_ttd(:), ftth(:)
  logical :: first

  if (storage_size(0.0) /= 32 .or. storage_size(0d0) /= 64) error stop 'unexpected real kinds'
  print '(a)', '{'
  print '(a)', '  "upstream_commit": "'//revision//'",'
  print '(a)', '  "resampling": ['
  first = .true.
  call sample_case('nonuniform_exact_and_interpolated', .false., [0d0, 0.3d0, 1.6d0, 2.2d0], &
    [-0d0, 4d0, -3d0, 2d0], [0d0, 0d0, 0.2d0, 0.3d0, 1d0, 2.2d0])
  call sample_case('single_knot', .false., [3d0], [-0d0], [3d0, 3d0])
  call sample_case('both_wings_and_knot_interior', .true., [-2d0, -0.2d0, 0d0, 0.2d0, 2d0], &
    [0.1d0, 2d0, 3d0, 2d0, 0.1d0], [-3d0, -2.1d0, -2d0, -0.1d0, 0d0, 1d0, 2d0, 2.1d0, 3d0])
  call sample_case('threshold_and_nonzero_final_point', .true., [0d0, 1d0, 2d0, 3d0, 4d0], &
    [0d0, dble(1e-38), nearest(dble(1e-38), 1d0), 0d0, -0.1d0], [0d0, 1d0, 2d0, 3d0, 4d0])
  call sample_case('last_target_is_first_positive', .true., [0d0, 1d0, 2d0], &
    [0d0, 0d0, 3d0], [0d0, 1d0, 2d0])
  call sample_case('no_overlap', .true., [2d0, 3d0], [1d0, 5d0], [0d0, 1d0, 4d0, 5d0])
  print '(a)', ''
  print '(a)', '  ],'
  print '(a)', '  "flux": ['
  first = .true.
  call flux_case('disk_flux', .false., 0d0, 0, .false.)
  call flux_case('disk_flux_with_hydrogen', .false., 0d0, 0, .true.)
  call flux_case('intensity_at_disk_center', .true., 1d0, 0, .false.)
  call flux_case('intensity_with_hydrogen_off_center', .true., .41d0, 0, .true.)
  call flux_case('extended_disk_flux', .false., 0d0, 1, .false.)
  call flux_case('extended_disk_flux_with_hydrogen', .false., 0d0, 1, .true.)
  print '(a)', ''
  print '(a)', '  ],'
  print '(a)', '  "voigt": ['
  first = .true.
  call voigt_case('gaussian_center', 0d0, 0d0, 1d0)
  call voigt_case('dawson_core', .2d0, .73d0, 2.1d-10)
  call voigt_case('dawson_taylor_terms', .91d0, 1.69d0, 2.1d-10)
  call voigt_case('continued_fraction_low_damping', 1.2d0, 1.2d0, 2.1d-10)
  call voigt_case('continued_fraction_high_damping', 2.8d0, 1.2d0, 2.1d-10)
  call voigt_case('four_point_inner_wing', .95d0, 4.3d0, 2.1d-10)
  call voigt_case('four_point_outer_wing', .015d0, 7.8d0, 2.1d-10)
  call voigt_case('two_point_outer_wing', .015d0, 20d0, 2.1d-10)
  print '(a)', ''
  print '(a)', '  ]'
  print '(a)', '}'

contains
  include 'ftlin3h.inc'

  subroutine sample_case(name, hydrogen, x, y, targets)
    character(*), intent(in) :: name
    logical, intent(in) :: hydrogen
    real*8, intent(in) :: x(:), y(:), targets(:)
    real*8 :: result(size(targets))
    character(64) :: bounds
    bounds = ''
    if (hydrogen) then
      allh = x
      tauhn = y
      m_ttd = targets
      m_dtot = size(targets)
      jjmax = size(x)
      allocate(ftth(m_dtot))
      call ftlin3h()
      result = ftth
      write (bounds, '(a,i0,a,i0)') ',"first":',m_dhmi,',"last":',m_dhpi
      deallocate(ftth)
    else
      call ftlin3(size(x), x, y, size(targets), targets, result)
    end if
    call emit(name, '"hydrogen":'//trim(merge('true ', 'false', hydrogen))// &
      ',"x":'//vector(x)//',"y":'//vector(y)//',"targets":'//vector(targets)//',"want":'//vector(result)//trim(bounds))
  end subroutine

  subroutine flux_case(name, disk_position, mu, quadrature, hydrogen)
    character(*), intent(in) :: name
    logical, intent(in) :: disk_position, hydrogen
    integer, intent(in) :: quadrature
    real*8, intent(in) :: mu
    integer, parameter :: n = 8
    real*8 :: column(MAX_MODELES_NTOT), opacity(MAX_MODELES_NTOT), h(MAX_MODELES_NTOT), source(0:MAX_MODELES_NTOT), value
    character(:), allocatable :: h_json
    character(1) :: extended
    column(1:n) = [.05d0,.2d0,.6d0,1.4d0,2.7d0,4.8d0,7.1d0,11d0]
    opacity(1:n) = [.8d0,.85d0,.84d0,.91d0,1.13d0,1.25d0,1.34d0,1.42d0]
    h(1:n) = [-.005d0,.04d0,.17d0,.61d0,1.16d0,2.95d0,4.55d0,7.8d0]
    source(0:n) = [.9d0,1.1d0,1.16d0,1.2d0,1.24d0,1.3d0,1.43d0,1.54d0,1.71d0]
    if (hydrogen) then
      value = flinh(opacity, source, column, n, disk_position, mu, quadrature, h)
      h_json = vector(h(1:n))
    else
      value = flin1(opacity, source, column, n, disk_position, mu, quadrature)
      h_json = 'null'
    end if
    write (extended, '(i1)') quadrature
    call emit(name, '"disk_position":'//trim(merge('true ', 'false', disk_position))// &
      ',"mu":'//bits(mu)//',"quadrature":'//extended//',"column":'//vector(column(1:n))// &
      ',"opacity":'//vector(opacity(1:n))//',"source":'//vector(source(0:n))//',"hydrogen_depth":'//h_json// &
      ',"want":'//bits(value))
  end subroutine

  subroutine voigt_case(name, damping, offset, width)
    character(*), intent(in) :: name
    real*8, intent(in) :: damping, offset, width
    call emit(name, '"damping":'//bits(damping)//',"offset":'//bits(offset)//',"width":'//bits(width)// &
      ',"want":'//bits(hjenor(damping, offset, width)))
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
