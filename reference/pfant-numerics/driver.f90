! SPDX-License-Identifier: GPL-3.0-or-later
program generate_fixtures
  use iso_fortran_env, only: int64
  implicit none
  include 'revision.inc'
  include 'tolerance.inc'

  ! Host variables used by the extracted diagnostic routine.
  logical :: config_allow
  character(256) :: lll
  character(7) :: diagnostic
  logical :: first
  real*8 :: below, above, qnan

  if (storage_size(0.0) /= 32 .or. storage_size(0d0) /= 64) error stop 'unexpected real kinds'
  below = nearest(K_EQ, -1d0)
  above = nearest(K_EQ, 1d0)
  qnan = transfer(int(z'7ff8000000000000', int64), 0d0)

  print '(a)', '{'
  print '(a)', '  "upstream_commit": "'//revision//'",'
  print '(a)', '  "tolerance": '//bits(K_EQ)//','
  print '(a)', '  "weights": ['
  first = .true.
  call weight_case('left_endpoint', 2d0, 6d0, 2d0)
  call weight_case('right_endpoint', 2d0, 6d0, 6d0)
  call weight_case('interior_rounding', 0d0, 3d0, 1d0)
  call weight_case('descending', 6d0, 2d0, 3d0)
  call weight_case('extrapolate_below', 2d0, 6d0, 1d0)
  call weight_case('extrapolate_above', 2d0, 6d0, 7d0)
  call weight_case('coincident', 2d0, 2d0, 3d0)
  call weight_case('width_just_below_tolerance', 0d0, below, below)
  call weight_case('width_at_tolerance', 0d0, K_EQ, K_EQ)
  call weight_case('width_just_above_tolerance', 0d0, above, above/2d0)

  print '(a)', ''
  print '(a)', '  ],'
  print '(a)', '  "blends": ['
  first = .true.
  call blend_case('interior_vector', 2d0, 6d0, 3d0, [2d0, 8d0], [6d0, -4d0])
  call blend_case('complement_rounding', 0d0, 3d0, 1d0, [0d0], [1d0])
  call blend_case('separate_product_rounding', 0d0, 4d0, 1d0, &
                  [nearest(1d0, 1d0)], [-3d0-2d0*spacing(3d0)])
  call blend_case('weight_one_copies_first', 2d0, 6d0, 2d0, [-0d0, 42d0], [0d0, qnan])
  call blend_case('nearly_equal_copies_first', 0d0, below, below, [-0d0, 42d0], [0d0, qnan])
  call blend_case('right_endpoint', 2d0, 6d0, 6d0, [2d0, 8d0], [6d0, -4d0])
  call blend_case('extrapolate', 2d0, 6d0, 7d0, [2d0, 8d0], [6d0, -4d0])

  print '(a)', ''
  print '(a)', '  ],'
  print '(a)', '  "brackets": ['
  first = .true.
  call bracket_case('interior', [4000d0, 4500d0, 5000d0], 4700d0, .false.)
  call bracket_case('exact_first', [0d0, 1d0], 0d0, .false.)
  call bracket_case('exact_interior', [-1d0, 0d0, 1d0], 0d0, .false.)
  call bracket_case('exact_last', [-1d0, 0d0], 0d0, .false.)
  call bracket_case('just_within_from_below', [-1d0, 0d0, 1d0], -below, .false.)
  call bracket_case('just_within_from_above', [-1d0, 0d0, 1d0], below, .false.)
  call bracket_case('at_match_tolerance_below', [-1d0, 0d0, 1d0], -K_EQ, .false.)
  call bracket_case('at_match_tolerance_above', [-1d0, 0d0, 1d0], K_EQ, .false.)
  call bracket_case('first_of_overlapping_matches', [0d0, below, 1d0], below, .false.)
  call bracket_case('first_duplicate', [0d0, 0d0, 1d0], 0d0, .false.)
  call bracket_case('single_point_inside', [0d0], below, .false.)
  call bracket_case('at_lower_range_tolerance', [0d0, 1d0], -K_EQ, .false.)
  call bracket_case('at_upper_range_tolerance', [-1d0, 0d0], K_EQ, .false.)
  call bracket_case('outside_below_allowed', [0d0, 1d0], -above, .true.)
  call bracket_case('outside_below_disallowed', [0d0, 1d0], -above, .false.)
  call bracket_case('outside_above_allowed', [-1d0, 0d0], above, .true.)
  call bracket_case('outside_above_disallowed', [-1d0, 0d0], above, .false.)
  call bracket_case('single_point_outside', [0d0], above, .true.)
  print '(a)', ''
  print '(a)', '  ]'
  print '(a)', '}'

contains
  include 'routines.inc'

  subroutine reference_weights(a, b, x, ka, kb)
    real*8, intent(in) :: a, b, x
    real*8, intent(out) :: ka, kb
    include 'weights.inc'
  end subroutine

  subroutine weight_case(name, a, b, x)
    character(*), intent(in) :: name
    real*8, intent(in) :: a, b, x
    real*8 :: ka, kb
    call reference_weights(a, b, x, ka, kb)
    call emit(name, '"a":'//bits(a)//',"b":'//bits(b)//',"x":'//bits(x)//',"want":'//bits(ka))
  end subroutine

  subroutine blend_case(name, a, b, x, va, vb)
    character(*), intent(in) :: name
    real*8, intent(in) :: a, b, x, va(:), vb(:)
    real*8 :: ka, kb, vx(size(va))
    call reference_weights(a, b, x, ka, kb)
    call interpol(ka, kb, va, vb, vx)
    call emit(name, '"a":'//vector(va)//',"b":'//vector(vb)//',"weight":'//bits(ka)//',"want":'//vector(vx))
  end subroutine

  subroutine bracket_case(name, grid, x, allow)
    character(*), intent(in) :: name
    real*8, intent(in) :: grid(:), x
    logical, intent(in) :: allow
    integer :: lower, upper
    character(32) :: indices
    config_allow = allow
    diagnostic = 'none'
    call search('grid', grid, size(grid), x, lower, upper)
    write (indices, '(a,i0,a,i0)') ',"lower":', lower, ',"upper":', upper
    call emit(name, '"grid":'//vector(grid)//',"x":'//bits(x)//trim(indices)// &
              ',"allow":'//trim(merge('true ', 'false', allow))//',"diagnostic":"'//trim(diagnostic)//'"')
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

  function real82str(value, decimals)
    real*8, intent(in) :: value
    integer, intent(in) :: decimals
    character(32) :: real82str, fmt
    write (fmt, '(a,i0,a)') '(f0.', decimals, ')'
    write (real82str, fmt) value
  end function

  subroutine log_warning(message)
    character(*), intent(in) :: message
    diagnostic = 'warning'
  end subroutine

  subroutine log_halt(message)
    character(*), intent(in) :: message
    diagnostic = 'halt'
  end subroutine

  subroutine log_and_halt(message)
    character(*), intent(in) :: message
    diagnostic = 'reject'
  end subroutine
end program
